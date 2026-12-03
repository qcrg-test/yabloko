export type WorkType = { id: number; code: string; name: string; category: string; order: number };

export function retainCompatible(ids: number[], types: WorkType[], category: string) {
  return category ? ids.filter((id) => types.some((type) => type.id === id && type.category === category)) : ids;
}
