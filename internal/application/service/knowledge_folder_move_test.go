package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type folderMoveRepoStub struct {
	interfaces.KnowledgeRepository

	movedIDs    []string
	movedTo     string
	moveCalls   int
	renameFrom  string
	renameTo    string
	renameCalls int

	renameDocResult     int64
	renameFoldersResult int64
	renameFoldersFrom   string
	renameFoldersTo     string
	renameFoldersCalls  int
	createCalls         int
	createdFolder       *types.KnowledgeFolder
	folders             []*types.KnowledgeFolder
	counts              []*types.KnowledgeFolderCount
}

func (r *folderMoveRepoStub) UpdateKnowledgeFolderPath(
	_ context.Context, _ uint64, _ string, ids []string, folderPath string,
) (int64, error) {
	r.moveCalls++
	r.movedIDs = ids
	r.movedTo = folderPath
	return int64(len(ids)), nil
}

func (r *folderMoveRepoStub) RenameKnowledgeFolderPath(
	_ context.Context, _ uint64, _ string, from string, to string,
) (int64, error) {
	r.renameCalls++
	r.renameFrom = from
	r.renameTo = to
	return r.renameDocResult, nil
}

func (r *folderMoveRepoStub) RenameKnowledgeFolderPaths(
	_ context.Context, _ uint64, _ string, from string, to string,
) (int64, error) {
	r.renameFoldersCalls++
	r.renameFoldersFrom = from
	r.renameFoldersTo = to
	return r.renameFoldersResult, nil
}

func (r *folderMoveRepoStub) CreateKnowledgeFolder(
	_ context.Context, folder *types.KnowledgeFolder,
) error {
	r.createCalls++
	r.createdFolder = folder
	return nil
}

func (r *folderMoveRepoStub) ListKnowledgeFolders(
	_ context.Context, _ uint64, _ string,
) ([]*types.KnowledgeFolder, error) {
	return r.folders, nil
}

func (r *folderMoveRepoStub) ListKnowledgeFolderCounts(
	_ context.Context, _ uint64, _ string,
) ([]*types.KnowledgeFolderCount, error) {
	return r.counts, nil
}

func folderMoveContext() context.Context {
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(1))
	return (&access.KBAccess{
		KnowledgeBase: &types.KnowledgeBase{
			ID:       "kb-1",
			TenantID: 1,
		},
		Caller:            types.CallerFromContext(ctx),
		EffectiveTenantID: 1,
		Permission:        types.OrgRoleEditor,
	}).Context(
		ctx,
	)
}

func TestMoveKnowledgeToFolderNormalizesDestination(t *testing.T) {
	repo := &folderMoveRepoStub{}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}

	affected, err := svc.MoveKnowledgeToFolder(folderMoveContext(), "kb-1", []string{"k1", "k2"}, "/docs//spec/")
	require.NoError(t, err)
	assert.Equal(t, int64(2), affected)
	assert.Equal(t, "docs/spec", repo.movedTo)
	assert.Equal(t, []string{"k1", "k2"}, repo.movedIDs)
}

func TestMoveKnowledgeToFolderAcceptsRootAndRejectsEmptyBatch(t *testing.T) {
	repo := &folderMoveRepoStub{}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}

	// The empty destination is meaningful: it files documents back at the top level.
	_, err := svc.MoveKnowledgeToFolder(folderMoveContext(), "kb-1", []string{"k1"}, "")
	require.NoError(t, err)
	assert.Equal(t, "", repo.movedTo)

	_, err = svc.MoveKnowledgeToFolder(folderMoveContext(), "kb-1", nil, "docs")
	assert.Error(t, err)
	assert.Equal(t, 1, repo.moveCalls, "an empty batch must not reach the repository")
}

func TestMoveKnowledgeToFolderRejectsTraversalAndUnsafeInput(t *testing.T) {
	repo := &folderMoveRepoStub{}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}

	_, err := svc.MoveKnowledgeToFolder(folderMoveContext(), "kb-1", []string{"k1"}, "../../etc/docs")
	require.NoError(t, err)
	assert.Equal(t, "etc/docs", repo.movedTo, "traversal must not escape the knowledge base")

	_, err = svc.MoveKnowledgeToFolder(folderMoveContext(), "kb-1", []string{"k1"}, "<script>alert(1)</script>")
	assert.Error(t, err, "folder names are rendered as tree labels, so unsafe input is rejected")
}

func TestRenameKnowledgeFolderValidatesPaths(t *testing.T) {
	repo := &folderMoveRepoStub{renameDocResult: 1}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}
	ctx := folderMoveContext()

	affected, err := svc.RenameKnowledgeFolder(ctx, "kb-1", "docs", "handbook")
	require.NoError(t, err)
	assert.Equal(t, int64(1), affected)
	assert.Equal(t, "docs", repo.renameFrom)
	assert.Equal(t, "handbook", repo.renameTo)

	// Renaming a folder into its own subtree would orphan that subtree.
	_, err = svc.RenameKnowledgeFolder(ctx, "kb-1", "docs", "docs/spec")
	assert.Error(t, err)

	// A sibling that merely shares the prefix is a legitimate destination.
	_, err = svc.RenameKnowledgeFolder(ctx, "kb-1", "docs", "docsets")
	require.NoError(t, err)

	_, err = svc.RenameKnowledgeFolder(ctx, "kb-1", "", "handbook")
	assert.Error(t, err)

	_, err = svc.RenameKnowledgeFolder(ctx, "kb-1", "docs", "")
	assert.Error(t, err)

	// Renaming to the same path is a no-op rather than a pointless write.
	before := repo.renameCalls
	affected, err = svc.RenameKnowledgeFolder(ctx, "kb-1", "docs", "/docs/")
	require.NoError(t, err)
	assert.Equal(t, int64(0), affected)
	assert.Equal(t, before, repo.renameCalls)
}

func (r *folderMoveRepoStub) GetKnowledgeBatch(
	_ context.Context,
	tenant uint64,
	ids []string,
) ([]*types.Knowledge, error) {
	rows := make([]*types.Knowledge, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, &types.Knowledge{ID: id, TenantID: tenant, KnowledgeBaseID: "kb-1"})
	}
	return rows, nil
}

func TestCreateKnowledgeFolderNormalizesAndPersists(t *testing.T) {
	repo := &folderMoveRepoStub{}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}

	folder, err := svc.CreateKnowledgeFolder(folderMoveContext(), "kb-1", " /Docs//Spec/ ")
	require.NoError(t, err)
	assert.Equal(t, "Docs/Spec", folder.FolderPath)
	assert.Equal(t, uint64(1), folder.TenantID)
	assert.Equal(t, "kb-1", folder.KnowledgeBaseID)
	assert.Equal(t, 1, repo.createCalls)
	require.NotNil(t, repo.createdFolder)
	assert.Equal(t, "Docs/Spec", repo.createdFolder.FolderPath)
}

func TestCreateKnowledgeFolderRejectsEmptyUnsafeAndDuplicatePaths(t *testing.T) {
	repo := &folderMoveRepoStub{}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}
	ctx := folderMoveContext()

	_, err := svc.CreateKnowledgeFolder(ctx, "kb-1", "   ")
	assert.Error(t, err)
	_, err = svc.CreateKnowledgeFolder(ctx, "kb-1", "<script>alert(1)</script>")
	assert.Error(t, err)
	assert.Equal(t, 0, repo.createCalls)

	// A folder already inferred from uploaded documents must not be re-created.
	repo.counts = []*types.KnowledgeFolderCount{{FolderPath: "docs/spec", Count: 2}}
	_, err = svc.CreateKnowledgeFolder(ctx, "kb-1", "docs/spec")
	assert.Error(t, err)
	// Its ancestor "docs" is already visible in the tree as well.
	_, err = svc.CreateKnowledgeFolder(ctx, "kb-1", "docs")
	assert.Error(t, err)
	assert.Equal(t, 0, repo.createCalls)

	// A sibling sharing only a name prefix is a different folder.
	_, err = svc.CreateKnowledgeFolder(ctx, "kb-1", "docsets")
	require.NoError(t, err)
	assert.Equal(t, 1, repo.createCalls)

	// Explicit folders are checked too, and new sub-folders under them are fine.
	repo.folders = []*types.KnowledgeFolder{{FolderPath: "docs"}}
	_, err = svc.CreateKnowledgeFolder(ctx, "kb-1", "docs")
	assert.Error(t, err)
	_, err = svc.CreateKnowledgeFolder(ctx, "kb-1", "docs/empty")
	require.NoError(t, err)
	assert.Equal(t, 2, repo.createCalls)
}

func TestListKnowledgeFolderTreeIncludesExplicitEmptyFoldersWithoutDoubleCounting(t *testing.T) {
	repo := &folderMoveRepoStub{
		counts: []*types.KnowledgeFolderCount{
			{FolderPath: "", Count: 1},
			{FolderPath: "docs", Count: 2},
		},
		folders: []*types.KnowledgeFolder{
			{FolderPath: "docs"},
			{FolderPath: "empty"},
			{FolderPath: "docs/empty-child"},
		},
	}
	svc := &knowledgeService{repo: repo}

	tree, err := svc.ListKnowledgeFolderTree(folderMoveContext(), "kb-1")
	require.NoError(t, err)
	assert.Equal(t, int64(1), tree.RootDocumentCount)
	assert.Equal(t, int64(3), tree.TotalDocumentCount)

	byPath := map[string]*types.KnowledgeFolderNode{}
	var walk func(nodes []*types.KnowledgeFolderNode)
	walk = func(nodes []*types.KnowledgeFolderNode) {
		for _, node := range nodes {
			byPath[node.Path] = node
			walk(node.Children)
		}
	}
	walk(tree.Folders)
	require.Contains(t, byPath, "empty")
	assert.Equal(t, int64(0), byPath["empty"].DocumentCount)
	require.Contains(t, byPath, "docs")
	assert.Equal(t, int64(2), byPath["docs"].DocumentCount, "explicit duplicate must not double count")
	require.Contains(t, byPath, "docs/empty-child")
	assert.Equal(t, int64(0), byPath["docs/empty-child"].TotalCount)
}

func TestRenameKnowledgeFolderCountsExplicitFolderOnlyMove(t *testing.T) {
	repo := &folderMoveRepoStub{renameFoldersResult: 1}
	svc := &knowledgeService{repo: repo, kbService: &writeKBLookup{kb: &types.KnowledgeBase{ID: "kb-1", TenantID: 1}}}

	affected, err := svc.RenameKnowledgeFolder(folderMoveContext(), "kb-1", "empty", "renamed")
	require.NoError(t, err)
	assert.Equal(t, int64(1), affected, "an empty explicit folder must still report a successful rename")
	assert.Equal(t, "empty", repo.renameFoldersFrom)
	assert.Equal(t, "renamed", repo.renameFoldersTo)
	assert.Equal(t, 1, repo.renameFoldersCalls)
}
