import React from 'react';
import { Stream } from '../../types';

/** The stream's Twitch chat. Twitch only shows it on the page's own host, named as parent. */
export function TwitchChat({ stream }: { stream: Stream }) {
  if (!stream.twitch) {
    return (
      <aside className="stream-chat empty-card" aria-label="Chat">
        <p>{stream.name} isn't a Twitch channel, so there's no chat to show.</p>
      </aside>
    );
  }
  const channel = encodeURIComponent(stream.name.toLowerCase());
  const parent = encodeURIComponent(window.location.hostname);
  return (
    <aside className="stream-chat" aria-label="Chat">
      <div className="stream-chat-header">
        <span>{stream.name} chat</span>
        <a href={`https://www.twitch.tv/${channel}`} target="_blank" rel="noreferrer">Open on Twitch ↗</a>
      </div>
      <iframe title={`${stream.name} chat`} src={`https://www.twitch.tv/embed/${channel}/chat?parent=${parent}&darkpopout`} />
    </aside>
  );
}
