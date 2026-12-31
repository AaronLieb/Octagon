import React, { useCallback, useEffect, useRef, useState } from 'react';
import '@fontsource/barlow-condensed/latin-600.css';
import '@fontsource/barlow-condensed/latin-700.css';
import '@fontsource/barlow-condensed/latin-800.css';
import '@fontsource/barlow-condensed/latin-900.css';
import '@fontsource/barlow-condensed/latin-700-italic.css';
import '@fontsource/barlow-condensed/latin-800-italic.css';
import '@fontsource/barlow-condensed/latin-900-italic.css';
import { Top8Response } from '../../types';
import { api, errorMessage } from '../../utils/api';
import { notify } from '../../utils/notifications';
import { HEIGHT, WIDTH, withoutCharacters } from './layout';
import { paint } from './paint';
import './Top8Graphic.css';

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
  const canvas = useRef<HTMLCanvasElement>(null);
  const dialog = useRef<HTMLDivElement>(null);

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
  }, []);

  useEffect(() => {
    if (!data?.finished || !canvas.current) return;
    let current = true;
    setDrawn(false);
    paint(canvas.current, data).then(
      () => current && setDrawn(true),
      err => current && setError(errorMessage(err)),
    );
    return () => {
      current = false;
    };
  }, [data]);

  const missing = data ? withoutCharacters(data).map(p => p.tag) : [];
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

        <div className="top8-preview">
          <canvas ref={canvas} width={WIDTH} height={HEIGHT} aria-label="Top 8 graphic preview" hidden={!data?.finished} />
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
        </div>

        <div className="top8-actions">
          <button type="button" className="btn btn-secondary" onClick={() => void load()} disabled={loading}>
            {loading ? 'Checking…' : 'Check again'}
          </button>
          <button type="button" className="btn btn-primary" onClick={download} disabled={!ready || saving}>
            Download PNG
          </button>
        </div>
      </div>
    </div>
  );
}
