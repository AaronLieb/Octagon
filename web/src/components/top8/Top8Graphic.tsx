import React, { useCallback, useEffect, useRef, useState } from 'react';
import '@fontsource/barlow-condensed/latin-600.css';
import '@fontsource/barlow-condensed/latin-700.css';
import '@fontsource/barlow-condensed/latin-800.css';
import '@fontsource/barlow-condensed/latin-900.css';
import '@fontsource/barlow-condensed/latin-700-italic.css';
import '@fontsource/barlow-condensed/latin-800-italic.css';
import '@fontsource/barlow-condensed/latin-900-italic.css';
import { AltRequest, Top8Response } from '../../types';
import { api, errorMessage } from '../../utils/api';
import { loadCharacters } from '../../utils/characters';
import { notify } from '../../utils/notifications';
import { CostumePicker } from './CostumePicker';
import { HEIGHT, Hit, WIDTH, withCostume, withoutCharacters } from './layout';
import { paint } from './paint';
import { tweetText, tweetUrl } from './tweet';
import './Top8Graphic.css';

const percent = (value: number, of: number) => `${(value / of) * 100}%`;

const hitKey = (hit: Hit) => `${hit.player} ${hit.character} ${hit.x} ${hit.y}`;

function names(tags: string[]) {
  return tags.length > 1 ? `${tags.slice(0, -1).join(', ')} and ${tags[tags.length - 1]}` : tags[0];
}

/** The top 8 graphic of a finished tournament, to check and download. */
export function Top8Graphic({ tournament, onClose }: { tournament: string; onClose: () => void }) {
  const [data, setData] = useState<Top8Response | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [drawn, setDrawn] = useState(false);
  const [saving, setSaving] = useState(false);
  const [hits, setHits] = useState<Hit[]>([]);
  const [picking, setPicking] = useState<Hit | null>(null);
  const [characterNames, setCharacterNames] = useState<Map<number, string>>(new Map());
  const canvas = useRef<HTMLCanvasElement>(null);
  const dialog = useRef<HTMLDivElement>(null);
  const preview = useRef<HTMLDivElement>(null);
  const targets = useRef(new Map<string, HTMLButtonElement>());
  const picture = useRef<Blob | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setData(await api<Top8Response>(`/api/results/top8?${new URLSearchParams({ tournament })}`));
      setError('');
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [tournament]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    dialog.current?.focus();
    loadCharacters().then(
      list => setCharacterNames(new Map(list.map(c => [c.id, c.name]))),
      () => {}, // the costumes are then named without their character
    );
  }, []);

  useEffect(() => {
    if (!data?.finished || !canvas.current) return;
    let current = true;
    setDrawn(false);
    picture.current = null;
    paint(canvas.current, data).then(
      found => {
        if (!current) return;
        setHits(found);
        setDrawn(true);
        canvas.current?.toBlob(blob => {
          if (current) picture.current = blob;
        }, 'image/png');
      },
      err => current && setError(errorMessage(err)),
    );
    return () => {
      current = false;
    };
  }, [data]);

  const missing = data ? withoutCharacters(data).map(p => p.tag) : [];

  const labelOf = (hit: Hit) => {
    const tag = data ? [...data.top8, ...data.redemption].find(p => p.id === hit.player)?.tag : undefined;
    const name = characterNames.get(hit.character) ?? 'character';
    return `${tag ?? 'This player'}’s ${name}`;
  };

  const closePicker = useCallback((refocus: boolean) => {
    if (refocus && picking) targets.current.get(hitKey(picking))?.focus();
    setPicking(null);
  }, [picking]);

  const choose = async (hit: Hit, costume: number) => {
    closePicker(true);
    if (costume === hit.costume) return;
    const label = labelOf(hit);
    setData(d => d && withCostume(d, hit.player, hit.character, costume));
    const body: AltRequest = { playerId: hit.player, character: hit.character, costume };
    try {
      await api('/api/alts', { method: 'PUT', body: JSON.stringify(body) });
      notify('ok', `${label} is costume ${costume} from now on`);
    } catch (err) {
      setData(d => d && withCostume(d, hit.player, hit.character, hit.costume));
      notify('error', `${label}’s costume couldn't be saved: ${errorMessage(err)}. Try again`);
    }
  };
  const ready = !!data?.finished && drawn && missing.length === 0;

  const download = () => {
    if (!canvas.current || !data) return;
    setSaving(true);
    canvas.current.toBlob(blob => {
      setSaving(false);
      if (!blob) {
        notify('error', "The top 8 graphic couldn't be saved: try again");
        return;
      }
      const link = document.createElement('a');
      const url = URL.createObjectURL(blob);
      link.href = url;
      link.download = `${data.slug}-top8.png`;
      link.click();
      // Safari starts the download after the click returns: the address must outlive it.
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      notify('ok', `Top 8 graphic downloaded as ${link.download}`);
    }, 'image/png');
  };

  const tweet = async () => {
    const drawing = canvas.current;
    if (!drawing || !data) return;
    const text = tweetText(data);
    const ready = picture.current;
    // On a phone the share sheet hands the picture and text to the X app; X's web composer can't take a picture.
    if (ready && window.matchMedia?.('(pointer: coarse)').matches && navigator.canShare) {
      const files = [new File([ready], `${data.slug}-top8.png`, { type: 'image/png' })];
      if (navigator.canShare({ files, text })) {
        try {
          await navigator.share({ files, text });
        } catch (err) {
          if ((err as Error).name !== 'AbortError') notify('error', `The top 8 graphic couldn't be shared: ${errorMessage(err)}`);
        }
        return;
      }
    }
    const png = ready ?? new Promise<Blob>((resolve, reject) => {
      drawing.toBlob(blob => (blob ? resolve(blob) : reject(new Error('no picture'))), 'image/png');
    });
    // Both start before anything is awaited: browsers block a new tab, and refuse to copy, once the click is past.
    const copying = navigator.clipboard.write([new ClipboardItem({ 'image/png': png })]);
    window.open(tweetUrl(text), '_blank', 'noopener');
    try {
      await copying;
      notify('ok', 'The top 8 graphic is copied: paste it into the post');
    } catch {
      notify('error', "The top 8 graphic couldn't be copied: download it and attach it to the post");
    }
  };

  return (
    <div className="top8-backdrop" onClick={e => e.target === e.currentTarget && onClose()}>
      <div
        ref={dialog}
        className="top8-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="top8-title"
        tabIndex={-1}
        onKeyDown={e => e.key === 'Escape' && onClose()}
      >
        <div className="top8-head">
          <h2 id="top8-title">Top 8 graphic</h2>
          <button type="button" className="btn btn-secondary" onClick={onClose}>Close <kbd>Esc</kbd></button>
        </div>

        <div className="top8-preview" ref={preview}>
          <canvas ref={canvas} width={WIDTH} height={HEIGHT} aria-label="Top 8 graphic preview" hidden={!data?.finished} />
          {data?.finished && hits.map(hit => (
            <button
              key={hitKey(hit)}
              ref={node => {
                if (node) targets.current.set(hitKey(hit), node);
                else targets.current.delete(hitKey(hit));
              }}
              type="button"
              className="top8-hit"
              style={{ left: percent(hit.x, WIDTH), top: percent(hit.y, HEIGHT), width: percent(hit.w, WIDTH), height: percent(hit.h, HEIGHT) }}
              aria-label={`${labelOf(hit)}: costume ${hit.costume}. Choose the costume`}
              aria-expanded={picking !== null && hitKey(picking) === hitKey(hit)}
              onClick={() => setPicking(hit)}
            />
          ))}
          {picking && (
            <CostumePicker
              hit={picking}
              label={labelOf(picking)}
              preview={preview.current}
              onPick={costume => void choose(picking, costume)}
              onClose={closePicker}
            />
          )}
          {!data && !error && <p className="top8-wait">Loading the top 8…</p>}
          {data && !data.finished && (
            <p className="top8-wait">Ultimate Singles isn't finished yet. The graphic is ready once every set is reported.</p>
          )}
        </div>

        <div className="top8-status" aria-live="polite">
          {error && <p className="top8-problem">{error}. Try again in a moment.</p>}
          {missing.length > 0 && (
            <p className="top8-problem">
              No characters are reported for {names(missing)}, so the graphic can't be downloaded yet. On the Run page,
              turn on Show completed, open one of their sets, pick the characters they played and report it again. Then
              check again here.
            </p>
          )}
          {data?.redemptionUnfinished && <p className="top8-note">Redemption isn't finished, so the graphic leaves it out.</p>}
          {hits.length > 0 && <p className="top8-note">Click a character to choose the costume its player uses: it is kept for next time.</p>}
        </div>

        <div className="top8-actions">
          <button type="button" className="btn btn-secondary" onClick={() => void load()} disabled={loading}>
            {loading ? 'Checking…' : 'Check again'}
          </button>
          <div className="top8-share">
            <button type="button" className="btn btn-secondary" onClick={() => void tweet()} disabled={!ready}>
              Tweet
            </button>
            <button type="button" className="btn btn-primary" onClick={download} disabled={!ready || saving}>
              Download PNG
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
