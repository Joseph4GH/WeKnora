export type ModelEditorSource = 'local' | 'remote'

export type ModelEditorType = 'chat' | 'embedding' | 'rerank' | 'vllm' | 'asr'

/**
 * modelType stays in the signature so callers describe which editor the
 * status belongs to; the tip applies to every local source now that ReRank
 * can use Ollama models too.
 */
export function shouldShowOllamaUnavailableTip(
  source: ModelEditorSource,
  modelType: ModelEditorType,
  ollamaServiceStatus: boolean | null,
): boolean {
  return source === 'local' && ollamaServiceStatus === false
}
