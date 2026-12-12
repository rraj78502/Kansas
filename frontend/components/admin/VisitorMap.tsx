"use client";

import "leaflet/dist/leaflet.css";
import "leaflet.markercluster/dist/MarkerCluster.css";
import { useEffect, useRef } from "react";
import type * as Leaflet from "leaflet";
import { countryColor, countryColors, countryName, formatDateTime, formatNumber, otherCountryColor, type MapPoint } from "@/lib/admin";

type Lib = typeof Leaflet;

/** Leaflet and markercluster touch `window`, so they load in the browser only. */
async function loadLeaflet(): Promise<Lib> {
  const L = (await import("leaflet")).default as unknown as Lib;
  (window as unknown as { L: Lib }).L = L; // markercluster 1.x extends the global L
  await import("leaflet.markercluster");
  return L;
}

/** Popup built from text nodes: page paths come from visitors, so never as HTML. */
function popupContent(p: MapPoint) {
  const el = (tag: string, text?: string, cls?: string) => {
    const e = document.createElement(tag);
    if (text) e.textContent = text;
    if (cls) e.className = cls;
    return e;
  };
  const box = el("div", undefined, "vm-popup");
  box.append(el("strong", p.city || "Unknown city"), el("div", countryName(p.country) || "Unknown country", "vm-sub"));
  box.append(el("div", `${formatNumber(p.visitors)} visitor${p.visitors === 1 ? "" : "s"} · ${formatNumber(p.visits)} visits`));
  if (p.pages.length) {
    box.append(el("div", "Pages visited", "vm-label"));
    const ul = el("ul");
    p.pages.forEach((pg) => ul.append(el("li", pg)));
    box.append(ul);
  }
  box.append(el("div", `Last visit ${formatDateTime(p.lastVisit)}`, "vm-sub"));
  return box;
}

export default function VisitorMap({ points }: { points: MapPoint[] }) {
  const holder = useRef<HTMLDivElement>(null);
  const state = useRef<{ L: Lib; map: Leaflet.Map; layer: Leaflet.MarkerClusterGroup } | null>(null);

  // Create the map once.
  useEffect(() => {
    let cancelled = false;
    loadLeaflet().then((L) => {
      if (cancelled || !holder.current) return;
      const map = L.map(holder.current, { worldCopyJump: true, minZoom: 1 }).setView([25, 40], 2);
      L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {
        maxZoom: 18,
        attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors',
      }).addTo(map);
      const layer = L.markerClusterGroup({
        showCoverageOnHover: false,
        maxClusterRadius: 45,
        iconCreateFunction: (cluster) => {
          const total = cluster.getAllChildMarkers().reduce((n, m) => n + ((m.options as { visitors?: number }).visitors ?? 1), 0);
          const size = total >= 100 ? 46 : total >= 10 ? 40 : 34;
          return L.divIcon({
            html: `<span>${total >= 1000 ? Math.round(total / 100) / 10 + "k" : total}</span>`,
            className: "vm-cluster",
            iconSize: [size, size],
          });
        },
      });
      map.addLayer(layer);
      state.current = { L, map, layer };
      holder.current.dispatchEvent(new Event("vm-ready"));
    });
    return () => {
      cancelled = true;
      state.current?.map.remove();
      state.current = null;
    };
  }, []);

  // Redraw markers when the data changes.
  useEffect(() => {
    const draw = () => {
      const s = state.current;
      if (!s) return;
      s.layer.clearLayers();
      const max = Math.max(1, ...points.map((p) => p.visitors));
      for (const p of points) {
        const size = Math.round(12 + 14 * Math.sqrt(p.visitors / max));
        const marker = s.L.marker([p.lat, p.lng], {
          icon: s.L.divIcon({
            className: "vm-dot",
            html: `<span style="background:${countryColor(p.country)};width:${size}px;height:${size}px"></span>`,
            iconSize: [size + 4, size + 4],
          }),
          title: `${p.city || "Unknown city"}, ${countryName(p.country)}: ${p.visitors} visitors`,
          visitors: p.visitors,
        } as Leaflet.MarkerOptions & { visitors: number });
        marker.bindPopup(() => popupContent(p));
        s.layer.addLayer(marker);
      }
      if (points.length) {
        const bounds = s.L.latLngBounds(points.map((p) => [p.lat, p.lng] as [number, number]));
        s.map.fitBounds(bounds.pad(0.3), { maxZoom: 6 });
      }
    };
    if (state.current) draw();
    const el = holder.current;
    el?.addEventListener("vm-ready", draw);
    return () => el?.removeEventListener("vm-ready", draw);
  }, [points]);

  return (
    <div className="vm">
      <div ref={holder} className="vm-map" role="region" aria-label="Map of visitor locations" />
      <ul className="vm-legend" aria-label="Marker colours">
        {countryColors.map((c) => (
          <li key={c.code}>
            <span className="vm-swatch" style={{ background: c.color }} />
            {c.label}
          </li>
        ))}
        <li>
          <span className="vm-swatch" style={{ background: otherCountryColor }} />
          Other countries
        </li>
        <li className="vm-note">Circle size = visitors. Numbered circles group nearby places; zoom in to split them.</li>
      </ul>
    </div>
  );
}
