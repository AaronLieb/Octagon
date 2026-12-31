import { confetti } from './confetti';

const fakeContext = () => {
  const fills: string[] = [];
  const context = {
    scale: vi.fn(), clearRect: vi.fn(), save: vi.fn(), restore: vi.fn(), translate: vi.fn(), rotate: vi.fn(),
    setTransform: vi.fn(), globalAlpha: 1,
    set fillStyle(color: string) { fills.push(color); },
    fillRect: vi.fn(),
  };
  return { context, fills };
};

let frames: FrameRequestCallback[];

beforeEach(() => {
  frames = [];
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation(cb => frames.push(cb));
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {});
  vi.spyOn(performance, 'now').mockReturnValue(0);
});

test('draws pieces in the given colours each frame until it fades, then clears', () => {
  const { context, fills } = fakeContext();
  const canvas = document.createElement('canvas');
  vi.spyOn(canvas, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D);
  const draws = [0.1, 0.9];
  let i = 0;
  confetti(canvas, ['red', 'blue'], () => draws[i++ % 2]);

  frames.shift()!(16);
  expect(context.fillRect).toHaveBeenCalledTimes(220);
  expect(new Set(fills)).toEqual(new Set(['red', 'blue']));
  expect(frames).toHaveLength(1);

  frames.shift()!(5000);
  expect(context.globalAlpha).toBe(0);
  expect(frames).toHaveLength(0);
});

test('stopping cancels the next frame and clears the canvas', () => {
  const { context } = fakeContext();
  const canvas = document.createElement('canvas');
  vi.spyOn(canvas, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D);
  const stop = confetti(canvas, ['red']);
  stop();
  expect(window.cancelAnimationFrame).toHaveBeenCalledWith(1);
  expect(context.clearRect).toHaveBeenCalledWith(0, 0, canvas.width, canvas.height);
});

test('does nothing without a canvas to draw on', () => {
  const canvas = document.createElement('canvas');
  vi.spyOn(canvas, 'getContext').mockReturnValue(null);
  confetti(canvas, ['red'])();
  expect(frames).toHaveLength(0);
});
