import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { Top8Player, Top8Response } from '../../types';
import { Hit } from './layout';
import { latestNotice } from '../../utils/notifications';
import { Top8Graphic } from './Top8Graphic';
import { paint } from './paint';

vi.mock('./paint', () => ({ paint: vi.fn() }));

const originalFetch = global.fetch;
const originalToBlob = HTMLCanvasElement.prototype.toBlob;
const ok = (body: unknown) => ({ ok: true, json: async () => body });
const player = (placement: number, tag: string, characters = [{ id: 1302, games: 3, costume: 1 }]): Top8Player => ({ id: tag, placement, tag, characters });

let top8: Top8Response;
let get: Mock;
let saved: { status: number; body: unknown };
let hits: Hit[];
let clicked: { href: string; download: string }[];
const settle = () => act(async () => {});

beforeEach(() => {
  top8 = {
    name: 'The Octagon #104', slug: 'octagon-104', startAt: '2026-12-29T18:30:00-08:00', entrants: 47, finished: true,
    top8: [player(1, 'Ann'), player(2, 'Bo')], redemption: [player(1, 'Dee')],
  };
  saved = { status: 200, body: { message: 'Costume saved' } };
  get = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.includes('/api/characters')) return ok({ characters: [{ id: 1302, name: 'Mario', aliases: [] }] });
    if (url.includes('/api/alts') && init?.method === 'PUT') return { ok: saved.status === 200, status: saved.status, json: async () => saved.body };
    return ok(top8);
  });
  global.fetch = get as any;
  hits = [];
  vi.mocked(paint).mockImplementation(async () => hits);
  HTMLCanvasElement.prototype.toBlob = function (done) {
    done(new Blob(['png'], { type: 'image/png' }));
  };
  URL.createObjectURL = vi.fn(() => 'blob:top8');
  URL.revokeObjectURL = vi.fn();
  clicked = [];
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    clicked.push({ href: this.href, download: this.download });
  });
});

afterEach(() => {
  global.fetch = originalFetch;
  HTMLCanvasElement.prototype.toBlob = originalToBlob;
});

const downloadButton = () => screen.getByRole('button', { name: 'Download PNG' });

test('draws a finished tournament’s top 8 and downloads it as a PNG named for the tournament', async () => {
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  expect(screen.getByText('Loading the top 8…')).toBeInTheDocument();
  expect(downloadButton()).toBeDisabled();
  await settle();

  expect(get.mock.calls[0][0]).toContain('/api/results/top8?tournament=octagon');
  const canvas = screen.getByLabelText('Top 8 graphic preview') as HTMLCanvasElement;
  expect([canvas.width, canvas.height]).toEqual([1920, 1080]);
  expect(paint).toHaveBeenCalledWith(canvas, top8);
  expect(downloadButton()).toBeEnabled();

  fireEvent.click(downloadButton());
  expect(clicked).toEqual([{ href: 'blob:top8', download: 'octagon-104-top8.png' }]);
  expect(latestNotice()).toMatchObject({ tone: 'ok', text: 'Top 8 graphic downloaded as octagon-104-top8.png' });
});

test('can’t be downloaded until every player shown has a character, and says how to report them', async () => {
  top8.top8[1].characters = [];
  top8.redemption[0].characters = [];
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();

  const problem = screen.getByText(/No characters are reported for Bo and Dee/);
  expect(problem).toHaveTextContent('On the Run page, turn on Show completed, open one of their sets, pick the characters they played and report it again.');
  expect(downloadButton()).toBeDisabled();

  top8.top8[1].characters = [{ id: 1331, games: 2, costume: 1 }];
  top8.redemption[0].characters = [{ id: 1338, games: 2, costume: 1 }];
  fireEvent.click(screen.getByRole('button', { name: 'Check again' }));
  await settle();
  expect(screen.queryByText(/No characters are reported/)).not.toBeInTheDocument();
  expect(downloadButton()).toBeEnabled();
});

test('waits for singles to finish, without drawing', async () => {
  top8 = { ...top8, finished: false, top8: [], redemption: [] };
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();

  expect(screen.getByText(/Ultimate Singles isn't finished yet/)).toBeInTheDocument();
  expect(paint).not.toHaveBeenCalled();
  expect(downloadButton()).toBeDisabled();
});

test('says when redemption is left out because it isn’t over', async () => {
  top8 = { ...top8, redemption: [], redemptionUnfinished: true };
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();

  expect(screen.getByText("Redemption isn't finished, so the graphic leaves it out.")).toBeInTheDocument();
  expect(downloadButton()).toBeEnabled();
});

test('a failed load says so and can be tried again', async () => {
  get.mockResolvedValueOnce({ ok: false, status: 500, json: async () => ({ error: 'start.gg is busy' }) });
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();

  expect(screen.getByText('start.gg is busy. Try again in a moment.')).toBeInTheDocument();
  expect(downloadButton()).toBeDisabled();

  fireEvent.click(screen.getByRole('button', { name: 'Check again' }));
  await settle();
  expect(screen.queryByText(/start.gg is busy/)).not.toBeInTheDocument();
  expect(downloadButton()).toBeEnabled();
});

test('a graphic that can’t be drawn can’t be downloaded', async () => {
  vi.mocked(paint).mockRejectedValue(new Error("This browser can't draw the graphic"));
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();

  expect(screen.getByText("This browser can't draw the graphic. Try again in a moment.")).toBeInTheDocument();
  expect(downloadButton()).toBeDisabled();
});

test('Esc, the Close button and a click outside close it', async () => {
  const onClose = vi.fn();
  render(<Top8Graphic tournament="octagon" onClose={onClose} />);
  await settle();
  const dialog = screen.getByRole('dialog', { name: 'Top 8 graphic' });
  expect(dialog).toHaveFocus();

  fireEvent.keyDown(dialog, { key: 'Escape' });
  fireEvent.click(screen.getByRole('button', { name: /^Close/ }));
  fireEvent.click(dialog.parentElement!);
  fireEvent.click(dialog);
  expect(onClose).toHaveBeenCalledTimes(3);
});

const annsMario: Hit = { player: 'Ann', character: 1302, costume: 1, x: 484, y: 56, w: 336, h: 480 };
const target = () => screen.getByRole('button', { name: /^Ann’s Mario: costume/ });
const puts = () => get.mock.calls.filter(([url, init]) => url.includes('/api/alts') && init?.method === 'PUT').map(([, init]) => JSON.parse(init.body));

test('a character on the graphic is a button over where it is drawn, which offers its costumes', async () => {
  hits = [annsMario];
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();

  expect(target()).toHaveAccessibleName('Ann’s Mario: costume 1. Choose the costume');
  const { left, top, width, height } = target().style;
  const want = [(484 / 1920) * 100, (56 / 1080) * 100, (336 / 1920) * 100, (480 / 1080) * 100];
  [left, top, width, height].forEach((value, i) => expect(parseFloat(value)).toBeCloseTo(want[i], 3));
  expect(screen.getByText(/Click a character to choose the costume its player uses/)).toBeInTheDocument();
  fireEvent.click(target());

  const picker = screen.getByRole('group', { name: 'Costume for Ann’s Mario' });
  const options = within(picker).getAllByRole('button');
  expect(options.map(b => b.getAttribute('aria-label'))).toEqual([1, 2, 3, 4, 5, 6, 7, 8].map(n => `Costume ${n}`));
  expect(options.map(b => b.querySelector('img')!.getAttribute('src'))).toEqual([1, 2, 3, 4, 5, 6, 7, 8].map(n => `/characters/1302/${n}.webp`));
  expect(options[0]).toHaveAttribute('aria-pressed', 'true');
  expect(options[0]).toHaveFocus();
  expect(target()).toHaveAttribute('aria-expanded', 'true');
});

test('choosing a costume redraws the graphic in it and saves it for the player', async () => {
  hits = [annsMario];
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();
  fireEvent.click(target());
  fireEvent.click(screen.getByRole('button', { name: 'Costume 4' }));
  await settle();

  expect(puts()).toEqual([{ playerId: 'Ann', character: 1302, costume: 4 }]);
  expect(vi.mocked(paint).mock.lastCall![1].top8[0].characters).toEqual([{ id: 1302, games: 3, costume: 4 }]);
  expect(vi.mocked(paint).mock.lastCall![1].top8[1].characters).toEqual([{ id: 1302, games: 3, costume: 1 }]);
  expect(screen.queryByRole('group', { name: /^Costume for/ })).not.toBeInTheDocument();
  expect(target()).toHaveFocus();
  expect(latestNotice()).toMatchObject({ tone: 'ok', text: 'Ann’s Mario is costume 4 from now on' });
});

test('a costume that can’t be saved is taken back, and says so', async () => {
  hits = [annsMario];
  saved = { status: 500, body: { error: 'disk full' } };
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();
  fireEvent.click(target());
  fireEvent.click(screen.getByRole('button', { name: 'Costume 6' }));
  await settle();

  expect(puts()).toEqual([{ playerId: 'Ann', character: 1302, costume: 6 }]);
  expect(vi.mocked(paint).mock.lastCall![1].top8[0].characters[0].costume).toBe(1);
  expect(latestNotice()).toMatchObject({ tone: 'error', text: 'Ann’s Mario’s costume couldn\'t be saved: disk full. Try again' });
});

test('the costumes are chosen by keyboard, and Esc closes them without closing the graphic', async () => {
  hits = [annsMario];
  const onClose = vi.fn();
  render(<Top8Graphic tournament="octagon" onClose={onClose} />);
  await settle();
  fireEvent.click(target());
  const picker = screen.getByRole('group', { name: 'Costume for Ann’s Mario' });
  fireEvent.keyDown(picker, { key: 'ArrowRight' });
  fireEvent.keyDown(picker, { key: 'ArrowDown' });
  expect(screen.getByRole('button', { name: 'Costume 6' })).toHaveFocus();
  fireEvent.keyDown(picker, { key: 'ArrowLeft' });
  fireEvent.keyDown(picker, { key: 'ArrowUp' });
  expect(screen.getByRole('button', { name: 'Costume 1' })).toHaveFocus();
  fireEvent.keyDown(picker, { key: 'End' });
  expect(screen.getByRole('button', { name: 'Costume 8' })).toHaveFocus();

  fireEvent.keyDown(picker, { key: 'Escape' });
  expect(screen.queryByRole('group', { name: /^Costume for/ })).not.toBeInTheDocument();
  expect(target()).toHaveFocus();
  expect(onClose).not.toHaveBeenCalled();
  expect(puts()).toEqual([]);
});

test('choosing the costume already drawn, or clicking elsewhere, changes nothing', async () => {
  hits = [{ ...annsMario, costume: 3 }];
  render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
  await settle();
  fireEvent.click(target());
  expect(screen.getByRole('button', { name: 'Costume 3' })).toHaveAttribute('aria-pressed', 'true');
  fireEvent.click(screen.getByRole('button', { name: 'Costume 3' }));
  await settle();
  fireEvent.click(target());
  fireEvent.pointerDown(screen.getByRole('heading', { name: 'Top 8 graphic' }));
  expect(screen.queryByRole('group', { name: /^Costume for/ })).not.toBeInTheDocument();
  expect(puts()).toEqual([]);
  expect(paint).toHaveBeenCalledTimes(1);
});

describe('Tweet', () => {
  const tweetButton = () => screen.getByRole('button', { name: 'Tweet' });
  const text = 'Congratulations to the top 8 of The Octagon #104!\n\n1st Ann\n2nd Bo\n\nRedemption winner: Dee';
  let write: Mock;
  let open: Mock;

  beforeEach(() => {
    write = vi.fn(async () => {});
    open = vi.fn();
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { write } });
    vi.stubGlobal('ClipboardItem', class { constructor(public items: Record<string, Promise<Blob>>) {} });
    vi.stubGlobal('open', open);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'canShare', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
  });

  const ready = async () => {
    render(<Top8Graphic tournament="octagon" onClose={() => {}} />);
    await settle();
    await settle();
  };

  test('waits, like the download, for a graphic that can be downloaded', async () => {
    top8 = { ...top8, top8: [player(1, 'Ann', [])] };
    await ready();
    expect(tweetButton()).toBeDisabled();
  });

  test('copies the picture and opens X’s composer with the placements', async () => {
    await ready();
    await act(async () => { fireEvent.click(tweetButton()); });
    const [[items]] = write.mock.calls;
    expect(await items[0].items['image/png']).toBeInstanceOf(Blob);
    expect(open).toHaveBeenCalledWith(`https://x.com/intent/post?${new URLSearchParams({ text })}`, '_blank', 'noopener');
    expect(latestNotice()).toMatchObject({ tone: 'ok', text: 'The top 8 graphic is copied: paste it into the post' });
  });

  test('opens the composer on the click itself, without waiting for the copy', async () => {
    write.mockReturnValue(new Promise(() => {}));
    await ready();
    fireEvent.click(tweetButton());
    expect(open).toHaveBeenCalledTimes(1);
    expect(write).toHaveBeenCalledTimes(1);
  });

  test('still opens the composer when the picture can’t be copied, and says to attach the download', async () => {
    write.mockRejectedValue(new Error('denied'));
    await ready();
    await act(async () => { fireEvent.click(tweetButton()); });
    expect(open).toHaveBeenCalledTimes(1);
    expect(latestNotice()).toMatchObject({ tone: 'error', text: "The top 8 graphic couldn't be copied: download it and attach it to the post" });
  });

  test('on a phone, shares the picture with the text instead', async () => {
    const share = vi.fn(async () => {});
    Object.defineProperty(navigator, 'canShare', { configurable: true, value: () => true });
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(pointer: coarse)' }));
    await ready();
    await act(async () => { fireEvent.click(tweetButton()); });
    expect(share).toHaveBeenCalledWith({ text, files: [expect.objectContaining({ name: 'octagon-104-top8.png', type: 'image/png' })] });
    expect(write).not.toHaveBeenCalled();
    expect(open).not.toHaveBeenCalled();
  });
});
