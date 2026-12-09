"use client";

import { forwardRef, useCallback, useEffect, useImperativeHandle, useRef, useState } from "react";

const VIEW = 440; // canvas pixels behind the 220px circle (2x for sharpness)
const OUT = 480; // size of the uploaded square

export type PhotoCropperHandle = {
  /** The cropped photo as a JPEG, or null when nothing changed. */
  export: () => Promise<Blob | null>;
};

type Props = { initialUrl?: string; onChange?: () => void };

/** Pick a photo, then drag and zoom it inside a circle to frame the face. */
const PhotoCropper = forwardRef<PhotoCropperHandle, Props>(function PhotoCropper({ initialUrl, onChange }, ref) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [img, setImg] = useState<HTMLImageElement | null>(null);
  const [zoom, setZoom] = useState(1);
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const [changed, setChanged] = useState(false);
  const [error, setError] = useState("");
  const drag = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null);

  const load = useCallback((src: string, isNew: boolean) => {
    const el = new Image();
    el.onload = () => {
      setImg(el);
      setZoom(1);
      setOffset({ x: 0, y: 0 });
      setChanged(isNew);
      setError("");
    };
    el.onerror = () => setError(isNew ? "That file isn't an image we can read. Try a JPEG or PNG." : "");
    el.src = src;
  }, []);

  useEffect(() => {
    if (initialUrl) load(initialUrl, false);
  }, [initialUrl, load]);

  // Scale that makes the image just cover the square, times the zoom.
  const scaleFor = useCallback((el: HTMLImageElement, size: number, z: number) => Math.max(size / el.naturalWidth, size / el.naturalHeight) * z, []);

  const clamp = useCallback(
    (o: { x: number; y: number }, z: number) => {
      if (!img) return o;
      const s = scaleFor(img, VIEW, z);
      const maxX = Math.max(0, (img.naturalWidth * s - VIEW) / 2);
      const maxY = Math.max(0, (img.naturalHeight * s - VIEW) / 2);
      return { x: Math.min(maxX, Math.max(-maxX, o.x)), y: Math.min(maxY, Math.max(-maxY, o.y)) };
    },
    [img, scaleFor],
  );

  const draw = useCallback(
    (ctx: CanvasRenderingContext2D, size: number) => {
      if (!img) return;
      const s = scaleFor(img, size, zoom);
      const k = size / VIEW;
      const w = img.naturalWidth * s;
      const h = img.naturalHeight * s;
      ctx.fillStyle = "#fff";
      ctx.fillRect(0, 0, size, size);
      ctx.imageSmoothingQuality = "high";
      ctx.drawImage(img, (size - w) / 2 + offset.x * k, (size - h) / 2 + offset.y * k, w, h);
    },
    [img, zoom, offset, scaleFor],
  );

  useEffect(() => {
    const ctx = canvasRef.current?.getContext("2d");
    if (ctx) draw(ctx, VIEW);
  }, [draw]);

  useImperativeHandle(
    ref,
    () => ({
      export: async () => {
        if (!img || !changed) return null;
        const c = document.createElement("canvas");
        c.width = c.height = OUT;
        draw(c.getContext("2d")!, OUT);
        return new Promise<Blob | null>((resolve) => c.toBlob((b) => resolve(b), "image/jpeg", 0.86));
      },
    }),
    [img, changed, draw],
  );

  function touched() {
    setChanged(true);
    onChange?.();
  }

  function onFile(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setError("Choose an image file (JPEG or PNG).");
      return;
    }
    if (file.size > 20 * 1024 * 1024) {
      setError("That image is over 20 MB. Choose a smaller one.");
      return;
    }
    const url = URL.createObjectURL(file);
    load(url, true);
    onChange?.();
  }

  function onPointerDown(e: React.PointerEvent) {
    if (!img) return;
    (e.target as Element).setPointerCapture(e.pointerId);
    drag.current = { x: e.clientX, y: e.clientY, ox: offset.x, oy: offset.y };
  }
  function onPointerMove(e: React.PointerEvent) {
    if (!drag.current) return;
    const k = VIEW / 220; // display px → canvas px
    setOffset(clamp({ x: drag.current.ox + (e.clientX - drag.current.x) * k, y: drag.current.oy + (e.clientY - drag.current.y) * k }, zoom));
    touched();
  }
  function onPointerUp() {
    drag.current = null;
  }

  return (
    <div className="cropper">
      <div
        className="crop-stage"
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerUp}
        aria-label="Photo preview. Drag to move the photo."
      >
        {img ? <canvas ref={canvasRef} width={VIEW} height={VIEW} /> : <div className="crop-empty">No photo. The website will show the student&apos;s initials.</div>}
      </div>
      <div className="crop-controls">
        <span className="btn btn-light file-btn">
          {img ? "Choose a different photo" : "Choose photo"}
          <input type="file" accept="image/jpeg,image/png,image/webp" onChange={onFile} aria-label="Choose photo" />
        </span>
        {img && (
          <>
            <label className="field" style={{ margin: 0 }}>
              <span style={{ fontWeight: 700, fontSize: "0.88rem" }}>Zoom</span>
              <input
                type="range"
                min={1}
                max={4}
                step={0.01}
                value={zoom}
                onChange={(e) => {
                  const z = Number(e.target.value);
                  setZoom(z);
                  setOffset((o) => clamp(o, z));
                  touched();
                }}
              />
            </label>
            <p className="hint" style={{ margin: 0 }}>
              Drag the photo and zoom in so the face fills the circle.
            </p>
          </>
        )}
        {error && <p className="field-error">{error}</p>}
      </div>
    </div>
  );
});

export default PhotoCropper;
