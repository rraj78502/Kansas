"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import ConfirmDialog from "@/components/admin/ConfirmDialog";
import Icon from "@/components/Icon";
import { adminApi, formatDateTime } from "@/lib/admin";

type StoredFile = {
  id: string;
  name: string;
  size: number;
  received: number;
  complete: boolean;
  uploadedBy: string;
  createdAt: string;
  updatedAt: string;
};
type Listing = { items: StoredFile[]; usedBytes: number; freeBytes: number; maxBytes: number; chunkSize: number };

type Job = {
  key: string;
  file: File;
  sent: number;
  status: "waiting" | "uploading" | "done" | "failed" | "cancelled";
  error?: string;
  speed?: number; // bytes per second
};

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let v = n;
  let i = -1;
  do {
    v /= 1024;
    i++;
  } while (v >= 1024 && i < units.length - 1);
  return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)} ${units[i]}`;
}

class UploadError extends Error {
  constructor(
    message: string,
    public status: number,
    public file?: StoredFile,
  ) {
    super(message);
  }
}

/** PUT one chunk with progress events (fetch can't report upload progress). */
function sendChunk(id: string, offset: number, blob: Blob, onProgress: (loaded: number) => void, signal: AbortSignal): Promise<StoredFile> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", `/api/admin/files/uploads/${id}?offset=${offset}`);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.setRequestHeader("X-Requested-With", "kansas-admin");
    xhr.upload.onprogress = (e) => onProgress(e.loaded);
    xhr.onload = () => {
      let data: { error?: string; file?: StoredFile } = {};
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        // not JSON: Cloudflare or nginx error page
      }
      if (xhr.status === 200 && data.file) resolve(data.file);
      else reject(new UploadError(data.error ?? `The server answered ${xhr.status}.`, xhr.status, data.file));
    };
    xhr.onerror = () => reject(new UploadError("Connection lost.", 0));
    xhr.ontimeout = () => reject(new UploadError("Timed out.", 0));
    xhr.timeout = 10 * 60 * 1000;
    signal.addEventListener("abort", () => xhr.abort());
    xhr.onabort = () => reject(new UploadError("Cancelled.", -1));
    xhr.send(blob);
  });
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

export default function FilesPage() {
  const [data, setData] = useState<Listing | null>(null);
  const [error, setError] = useState("");
  const [jobs, setJobs] = useState<Job[]>([]);
  const [removing, setRemoving] = useState<StoredFile | null>(null);
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const aborts = useRef(new Map<string, AbortController>());
  const running = useRef(false);
  const queue = useRef<Job[]>([]);
  const dataRef = useRef<Listing | null>(null);

  const load = useCallback(() => {
    return adminApi<Listing>("/files")
      .then((d) => {
        setData(d);
        dataRef.current = d;
        setError("");
      })
      .catch((e) => setError(e.message));
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  const patch = (key: string, p: Partial<Job>) => setJobs((js) => js.map((j) => (j.key === key ? { ...j, ...p } : j)));
  const uploading = jobs.some((j) => j.status === "uploading" || j.status === "waiting");

  useEffect(() => {
    if (!uploading) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [uploading]);

  async function upload(job: Job) {
    const { file, key } = job;
    const ctrl = new AbortController();
    aborts.current.set(key, ctrl);
    patch(key, { status: "uploading", error: undefined });
    try {
      // Resume an unfinished upload of the same file, or start a new one.
      const listing = dataRef.current;
      let stored = listing?.items.find((f) => !f.complete && f.name === file.name && f.size === file.size);
      let chunkSize = listing?.chunkSize ?? 32 << 20;
      if (!stored) {
        const r = await adminApi<{ file: StoredFile; chunkSize: number }>("/files/uploads", { method: "POST", body: { name: file.name, size: file.size } });
        stored = r.file;
        chunkSize = r.chunkSize;
        load();
      }
      let offset = stored.received;
      let tries = 0;
      let started = performance.now();
      let startedAt = offset;
      while (offset < file.size) {
        if (ctrl.signal.aborted) throw new UploadError("Cancelled.", -1);
        const end = Math.min(offset + chunkSize, file.size);
        try {
          const base = offset;
          const f = await sendChunk(stored.id, offset, file.slice(offset, end), (loaded) => {
            const secs = (performance.now() - started) / 1000;
            patch(key, { sent: base + loaded, speed: secs > 1 ? (base + loaded - startedAt) / secs : undefined });
          }, ctrl.signal);
          offset = f.received;
          tries = 0;
          patch(key, { sent: offset });
        } catch (e) {
          const err = e as UploadError;
          if (err.status === -1) throw err;
          if (err.status === 409 && err.file) {
            offset = err.file.received; // server is elsewhere: carry on from there
            continue;
          }
          if (err.status === 404 || err.status === 401 || err.status === 507) throw err;
          if (++tries > 6) throw err;
          patch(key, { error: `${err.message} Retrying…` });
          await sleep(Math.min(30000, 1000 * 2 ** tries));
          started = performance.now();
          startedAt = offset;
          patch(key, { error: undefined });
        }
      }
      patch(key, { status: "done", sent: file.size });
    } catch (e) {
      const err = e as UploadError;
      patch(key, err.status === -1 ? { status: "cancelled" } : { status: "failed", error: err.message || "Upload failed." });
    } finally {
      aborts.current.delete(key);
      load();
    }
  }

  async function runQueue() {
    if (running.current) return;
    running.current = true;
    try {
      for (let job = queue.current.shift(); job; job = queue.current.shift()) await upload(job);
    } finally {
      running.current = false;
    }
  }

  function addFiles(list: FileList | null) {
    if (!list?.length) return;
    const added = Array.from(list).map((file) => ({ key: `${file.name}-${file.size}-${Math.random()}`, file, sent: 0, status: "waiting" as const }));
    setJobs((js) => [...js.filter((j) => j.status !== "done"), ...added]);
    queue.current.push(...added);
    runQueue();
  }

  function cancel(job: Job) {
    queue.current = queue.current.filter((j) => j.key !== job.key);
    aborts.current.get(job.key)?.abort();
    if (job.status === "waiting") patch(job.key, { status: "cancelled" });
  }

  async function remove() {
    if (!removing) return;
    setBusy(true);
    try {
      await adminApi(`/files/${removing.id}`, { method: "DELETE" });
      setRemoving(null);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't delete.");
      setRemoving(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="admin-head">
        <div>
          <h1>Files</h1>
          <p>Private files kept on the server, for development. Only signed-in admins can see or download them.</p>
        </div>
      </div>
      {error && <div className="alert alert-error">{error}</div>}

      <div
        className={`fs-drop${dragging ? " is-over" : ""}`}
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          addFiles(e.dataTransfer.files);
        }}
      >
        <Icon name="download" size={28} />
        <p>
          <strong>Drop files here</strong> or{" "}
          <button type="button" className="link-btn" onClick={() => inputRef.current?.click()}>
            choose files
          </button>
        </p>
        <p className="muted">
          Any type and size, sent in pieces so big files work. If an upload stops, choose the same file again to carry on.
          {data && (
            <>
              {" "}
              Space left for new files: <strong>{formatBytes(data.maxBytes)}</strong>.
            </>
          )}
        </p>
        <input
          ref={inputRef}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            addFiles(e.target.files);
            e.target.value = "";
          }}
        />
      </div>

      {jobs.length > 0 && (
        <ul className="fs-jobs" aria-live="polite">
          {jobs.map((j) => {
            const pct = j.file.size ? Math.floor((j.sent / j.file.size) * 100) : 100;
            const left = j.speed ? (j.file.size - j.sent) / j.speed : 0;
            return (
              <li key={j.key} className={`fs-job is-${j.status}`}>
                <div className="fs-job-top">
                  <strong className="fs-name">{j.file.name}</strong>
                  <span className="muted">
                    {formatBytes(j.sent)} of {formatBytes(j.file.size)}
                    {j.status === "uploading" && j.speed ? ` · ${formatBytes(j.speed)}/s · about ${left > 90 ? `${Math.ceil(left / 60)} min` : `${Math.ceil(left)} s`} left` : ""}
                  </span>
                  {(j.status === "uploading" || j.status === "waiting") && (
                    <button className="link-btn danger" onClick={() => cancel(j)}>
                      Cancel
                    </button>
                  )}
                  {(j.status === "failed" || j.status === "cancelled") && (
                    <button
                      className="link-btn"
                      onClick={() => {
                        const again = { ...j, status: "waiting" as const };
                        patch(j.key, { status: "waiting", error: undefined });
                        queue.current.push(again);
                        runQueue();
                      }}
                    >
                      Try again
                    </button>
                  )}
                </div>
                <div className="fs-bar" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label={`${j.file.name} upload`}>
                  <span style={{ width: `${pct}%` }} />
                </div>
                <span className="fs-status">
                  {j.status === "waiting" && "Waiting…"}
                  {j.status === "uploading" && (j.error ?? `${pct}%`)}
                  {j.status === "done" && "Uploaded"}
                  {j.status === "cancelled" && "Cancelled. The part already sent is kept for 3 days; choose the file again to carry on."}
                  {j.status === "failed" && (j.error ?? "Failed")}
                </span>
              </li>
            );
          })}
        </ul>
      )}

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>File</th>
              <th className="num">Size</th>
              <th>Uploaded</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {!data ? (
              <tr>
                <td colSpan={4} className="empty">
                  Loading…
                </td>
              </tr>
            ) : data.items.length === 0 ? (
              <tr>
                <td colSpan={4} className="empty">
                  No files yet.
                </td>
              </tr>
            ) : (
              data.items.map((f) => (
                <tr key={f.id}>
                  <td>
                    {f.complete ? (
                      <a href={`/api/admin/files/${f.id}`} download={f.name} className="fs-name">
                        {f.name}
                      </a>
                    ) : (
                      <span className="fs-name">{f.name}</span>
                    )}
                    {!f.complete && (
                      <span className="sub">
                        Unfinished: {Math.floor((f.received / f.size) * 100)}% uploaded. Choose the same file to carry on; deleted after 3 days untouched.
                      </span>
                    )}
                  </td>
                  <td className="num">{formatBytes(f.size)}</td>
                  <td className="muted">
                    {formatDateTime(f.createdAt)}
                    {f.uploadedBy && <span className="sub">by {f.uploadedBy}</span>}
                  </td>
                  <td className="num">
                    <div className="row-actions">
                      {f.complete && (
                        <a className="btn btn-light btn-sm" href={`/api/admin/files/${f.id}`} download={f.name}>
                          Download
                        </a>
                      )}
                      <button className="btn btn-danger btn-sm" onClick={() => setRemoving(f)} disabled={jobs.some((j) => j.status === "uploading" && j.file.name === f.name && j.file.size === f.size)}>
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
      {data && (
        <p className="muted fs-usage">
          {data.items.length} {data.items.length === 1 ? "file" : "files"}, {formatBytes(data.usedBytes)} in total · {formatBytes(data.freeBytes)} free on the server.
          Files here are not in the nightly backup.
        </p>
      )}

      {removing && (
        <ConfirmDialog
          title="Delete file?"
          message={`${removing.name} (${formatBytes(removing.size)}) will be removed from the server. This can't be undone.`}
          busy={busy}
          onConfirm={remove}
          onCancel={() => setRemoving(null)}
        />
      )}
    </>
  );
}
