import React, { useEffect, useRef, useState } from 'react';
import { confetti } from './confetti';
import { Random, spin } from './spin';

/** How long a spin takes, matching the transition in Wheel.css. */
export const SPIN_MS = 7000;

const RADIUS = 88;
const HUB = 22;
const BULBS = 24;
const TEXT_AT = (RADIUS + HUB) / 2;
const TEXT_ROOM = RADIUS - HUB - 8;
const COLORS = 6;

const point = (degrees: number, r = RADIUS) => {
  const radians = (degrees * Math.PI) / 180;
  return `${(r * Math.sin(radians)).toFixed(3)} ${(-r * Math.cos(radians)).toFixed(3)}`;
};

/** Each segment's colour, never the same as its neighbours' when there's more than one. */
function colorOf(index: number, count: number): number {
  const color = index % COLORS;
  return index === count - 1 && color === 0 && count > 1 ? 2 : color;
}

function fontSize(name: string, count: number): number {
  const across = count === 1 ? 14 : Math.min(14, 0.5 * ((2 * Math.PI * TEXT_AT) / count));
  return Math.min(across, TEXT_ROOM / (Math.max(name.length, 1) * 0.6));
}

const reducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;

interface WheelProps {
  names: string[];
  random?: Random;
}

/** A wheel of `names` that picks one at random, then shows them with confetti. */
export function Wheel({ names: live, random = Math.random }: WheelProps) {
  const [rotation, setRotation] = useState(0);
  const [animated, setAnimated] = useState(false);
  const [spinning, setSpinning] = useState<string[] | null>(null);
  const [winner, setWinner] = useState<string | null>(null);
  // The names stay as they were spun until the winner is cleared, whatever a refresh brings.
  const names = spinning ?? live;
  const canvas = useRef<HTMLCanvasElement>(null);
  const timer = useRef<number | undefined>(undefined);
  const stopConfetti = useRef<() => void>(() => {});

  useEffect(() => () => {
    window.clearTimeout(timer.current);
    stopConfetti.current();
  }, []);

  const start = () => {
    if (live.length === 0 || (spinning && !winner)) return;
    stopConfetti.current();
    const entries = [...live];
    const still = reducedMotion();
    const result = spin(entries.length, rotation, random);
    setSpinning(entries);
    setWinner(null);
    setAnimated(!still);
    setRotation(result.rotation);
    timer.current = window.setTimeout(() => {
      setWinner(entries[result.winner]);
      if (!still && canvas.current) {
        const style = getComputedStyle(canvas.current);
        const colors = Array.from({ length: COLORS }, (_, i) => style.getPropertyValue(`--wheel-${i + 1}`).trim()).filter(Boolean);
        stopConfetti.current = confetti(canvas.current, [...colors, style.getPropertyValue('--wheel-sparkle').trim()]);
      }
    }, still ? 0 : SPIN_MS);
  };

  const clear = () => {
    stopConfetti.current();
    setWinner(null);
    setSpinning(null);
  };

  const size = 360 / Math.max(names.length, 1);
  const turning = spinning !== null && winner === null;

  return (
    <div className="wheel-area">
      <div className={`wheel-stage ${names.length === 0 ? 'empty' : ''} ${turning ? 'turning' : ''}`}>
        <svg className="wheel-pointer" viewBox="0 0 40 52" aria-hidden="true">
          <path d="M5 5 H35 L20 46 Z" />
        </svg>
        <svg
          className={`wheel ${animated ? 'animated' : ''}`}
          viewBox="-100 -100 200 200"
          style={{ transform: `rotate(${rotation}deg)` }}
          role="img"
          aria-label={names.length ? `Wheel of ${names.join(', ')}` : 'Empty wheel'}
        >
          <circle r={RADIUS + 10} className="wheel-rim" />
          {Array.from({ length: BULBS }, (_, i) => (
            <circle
              key={i}
              className={`wheel-bulb ${i % 2 ? 'odd' : ''}`}
              cy={-(RADIUS + 5)}
              r={1.8}
              transform={`rotate(${(i * 360) / BULBS})`}
            />
          ))}
          {names.length === 1 && <circle r={RADIUS} className="wheel-segment color-0" />}
          {names.length > 1 && names.map((name, i) => (
            <path
              key={i}
              className={`wheel-segment color-${colorOf(i, names.length)}`}
              d={`M0 0 L${point(i * size)} A${RADIUS} ${RADIUS} 0 ${size > 180 ? 1 : 0} 1 ${point((i + 1) * size)} Z`}
            />
          ))}
          {names.map((name, i) => (
            <text
              key={i}
              className="wheel-name"
              transform={`rotate(${(i + 0.5) * size - 90}) translate(${TEXT_AT} 0)${(i + 0.5) * size > 180 ? ' rotate(180)' : ''}`}
              fontSize={fontSize(name, names.length).toFixed(2)}
              textAnchor="middle"
              dominantBaseline="central"
            >
              {name}
            </text>
          ))}
        </svg>
        <button
          type="button"
          className="wheel-hub"
          aria-label="Spin"
          disabled={names.length === 0 || turning}
          onClick={winner ? () => { clear(); start(); } : start}
        >
          {names.length === 0 ? '🫗' : turning ? '🍹' : 'Spin!'}
        </button>
      </div>
      {winner && (
        <div className="wheel-winner" role="status" aria-label={`${winner} wins a free drink`}>
          <p className="wheel-winner-drink" aria-hidden="true">🍹</p>
          <p className="wheel-winner-name">{winner}</p>
          <div className="wheel-winner-actions">
            <button type="button" className="wheel-button" onClick={() => { clear(); start(); }}>Spin again</button>
            <button type="button" className="wheel-button quiet" aria-label="Back to the wheel" onClick={clear}>✕</button>
          </div>
        </div>
      )}
      <canvas ref={canvas} className="wheel-confetti" aria-hidden="true" />
    </div>
  );
}
