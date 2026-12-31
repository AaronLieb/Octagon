import { Fill, HEIGHT, Op, WIDTH, gradedKey } from './layout';

function fillStyle(ctx: CanvasRenderingContext2D, fill: Fill): string | CanvasGradient {
  if (typeof fill === 'string') return fill;
  const gradient = 'radius' in fill
    ? ctx.createRadialGradient(fill.center[0], fill.center[1], 0, fill.center[0], fill.center[1], fill.radius)
    : ctx.createLinearGradient(fill.from[0], fill.from[1], fill.to[0], fill.to[1]);
  for (const [at, color] of fill.stops) gradient.addColorStop(at, color);
  return gradient;
}

/** Draws the graphic's operations in order. An image that didn't load is left out. */
export function draw(ctx: CanvasRenderingContext2D, ops: Op[], images: Map<string, CanvasImageSource>) {
  ctx.clearRect(0, 0, WIDTH, HEIGHT);
  for (const op of ops) {
    ctx.save();
    switch (op.kind) {
      case 'rect':
        if (op.fill) {
          ctx.fillStyle = fillStyle(ctx, op.fill);
          ctx.fillRect(op.x, op.y, op.w, op.h);
        }
        if (op.stroke) {
          const width = op.lineWidth ?? 1;
          ctx.strokeStyle = op.stroke;
          ctx.lineWidth = width;
          ctx.strokeRect(op.x + width / 2, op.y + width / 2, op.w - width, op.h - width);
        }
        break;
      case 'poly':
        ctx.beginPath();
        op.points.forEach(([x, y], i) => (i ? ctx.lineTo(x, y) : ctx.moveTo(x, y)));
        ctx.closePath();
        // The fill covers the inner half of the outline, which then only rings the shape.
        if (op.stroke) {
          ctx.strokeStyle = op.stroke;
          ctx.lineWidth = op.lineWidth ?? 1;
          ctx.stroke();
        }
        if (op.fill) {
          ctx.fillStyle = fillStyle(ctx, op.fill);
          ctx.fill();
        }
        break;
      case 'lines':
        ctx.strokeStyle = op.color;
        ctx.lineWidth = 1;
        ctx.beginPath();
        for (const [x1, y1, x2, y2] of op.lines) {
          ctx.moveTo(x1, y1);
          ctx.lineTo(x2, y2);
        }
        ctx.stroke();
        break;
      case 'text':
        ctx.font = op.font;
        ctx.fillStyle = op.color;
        ctx.textAlign = op.align ?? 'left';
        ctx.textBaseline = 'alphabetic';
        ctx.letterSpacing = `${op.spacing ?? 0}px`;
        ctx.fillText(op.text, op.x, op.y);
        break;
      case 'image': {
        const image = images.get(op.grade ? gradedKey(op.src, op.grade) : op.src);
        if (!image) break;
        if (op.clip) {
          ctx.beginPath();
          ctx.rect(op.clip.x, op.clip.y, op.clip.w, op.clip.h);
          ctx.clip();
        }
        if (op.shadow) {
          ctx.shadowColor = 'rgba(0, 0, 0, 0.6)';
          ctx.shadowBlur = op.shadow;
          ctx.shadowOffsetY = op.shadow * 0.7;
        }
        ctx.drawImage(image, op.x, op.y, op.w, op.h);
        break;
      }
    }
    ctx.restore();
  }
}
