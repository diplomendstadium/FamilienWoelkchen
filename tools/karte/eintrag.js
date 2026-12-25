// Browserbündel der Karte (SPEC.md 10.8): MapLibre GL JS und der Kartenstil
// von Protomaps. Kacheln, Worker und Stil kommen vom eigenen Server;
// Schriften zeichnet der Browser selbst (kein Glyphen-Server, keine Symbole).
import { AttributionControl, LngLatBounds, Map, Marker, NavigationControl, ScaleControl, setWorkerUrl } from "maplibre-gl";
import { layers, namedFlavor } from "@protomaps/basemaps";

setWorkerUrl("/karte/arbeiter.js");

// Immer die helle Fassung: Die dunkle ist auf Handys kaum lesbar.
function stil(kacheln) {
  const ebenen = layers("karte", namedFlavor("light"), { lang: "de" })
    .filter((e) => e.id !== "pois" && !(e.layout && e.layout["icon-image"] && !e.layout["text-field"]))
    .map((e) => {
      if (!e.layout) return e;
      const l = {};
      for (const k of Object.keys(e.layout)) if (!k.startsWith("icon-")) l[k] = e.layout[k];
      const p = {};
      for (const k of Object.keys(e.paint || {})) if (!k.startsWith("icon-")) p[k] = e.paint[k];
      const neu = { ...e, layout: l, paint: p };
      // Namen kleiner Straßen stehen erst in Stufe 14 (tools/karte/verkleinern).
      if (e.id === "roads_labels_minor") Object.assign(neu, { source: "namen", minzoom: 14 });
      return neu;
    });
  return {
    version: 8,
    sources: { namen: { type: "vector", tiles: [kacheln], minzoom: 14, maxzoom: 14 }, karte: { type: "vector", tiles: [kacheln], minzoom: 0, maxzoom: 13,
      attribution: '© <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer noopener">OpenStreetMap</a>' } },
    layers: ebenen,
  };
}

export { AttributionControl, LngLatBounds, Map, Marker, NavigationControl, ScaleControl, stil };
