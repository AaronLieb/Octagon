import type { Mock } from 'vitest';
import React from 'react';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { Top8Player, Top8Response } from '../../types';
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
let clicked: { href: string; download: string }[];
const settle = () => act(async () => {});

beforeEach(() => {
  top8 = {
    name: 'The Octagon #104', slug: 'octagon-104', startAt: '2026-12-29T18:30:00-08:00', entrants: 47, finished: true,
    top8: [player(1, 'Ann'), player(2, 'Bo')], redemption: [player(1, 'Dee')],
  };
  get = vi.fn(async () => ok(top8));
  global.fetch = get as any;
  vi.mocked(paint).mockResolvedValue(undefined);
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
