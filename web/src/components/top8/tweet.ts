import { Top8Response } from '../../types';
import { ordinal } from '../../utils/ordinal';

/** The post that goes with a top 8 graphic: singles' top 8, then redemption's winner. */
export function tweetText(data: Top8Response) {
  const lines = [`Congratulations to the top 8 of ${data.name}!`, ''];
  lines.push(...data.top8.map(p => `${ordinal(p.placement)} ${p.tag}`));
  const winner = data.redemption.find(p => p.placement === 1);
  if (winner) lines.push('', `Redemption winner: ${winner.tag}`);
  return lines.join('\n');
}

export function tweetUrl(text: string) {
  return `https://x.com/intent/post?${new URLSearchParams({ text })}`;
}
