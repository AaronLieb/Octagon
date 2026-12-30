/** The most a rating bias can move a player, either way, in placement groups. */
export const MAX_BIAS_SPR = 5;

export const biasText = (spr: number) => (spr > 0 ? `+${spr}` : `−${-spr}`);

export function biasMeaning(spr: number) {
  const groups = Math.abs(spr) === 1 ? 'placement group' : 'placement groups';
  return `Seeded ${Math.abs(spr)} ${groups} ${spr > 0 ? 'better' : 'worse'} than their rating`;
}
