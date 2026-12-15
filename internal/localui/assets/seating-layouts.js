// Room geometry and starting layouts for the seating chart, sized for a class.
// Kept apart from seating.js so the layouts can be checked without a page.
(function (root) {
  'use strict';
  const W = 1000, H = 640, SW = 92, SH = 42, G = 6, P = 9;
  // Seat grid of each table: columns and rows when not turned.
  const SEATS = {quad: [2, 2], tri: [2, 2], pair: [2, 1], single: [1, 1], six: [3, 2], row4: [4, 1]};
  const LANDMARK = {desk: [150, 70], door: [20, 90]};
  // Where tables may go: clear of the board label, the door and the teacher's desk.
  const TOP = 50, BOTTOM = 545, LEFT = 30, RIGHT = W - 10;

  function dims(it) {
    if (SEATS[it.type]) {
      const [c, r] = SEATS[it.type]; const cols = it.rot ? r : c, rows = it.rot ? c : r;
      return {cols, rows, w: P * 2 + cols * SW + (cols - 1) * G, h: P * 2 + rows * SH + (rows - 1) * G};
    }
    const [w, h] = LANDMARK[it.type];
    return it.rot ? {w: h, h: w} : {w, h};
  }
  // A table of 3 is two seats side by side with one centered across from them;
  // turned, the single seat moves to the other side.
  function cells(it) {
    const d = dims(it);
    if (it.type === 'tri') return it.rot ? [[0.5, 0], [0, 1], [1, 1]] : [[0, 0], [1, 0], [0.5, 1]];
    const out = [];
    for (let r = 0; r < d.rows; r++) for (let c = 0; c < d.cols; c++) out.push([c, r]);
    return out;
  }
  function seatsOf(it) {
    if (!SEATS[it.type]) return [];
    return cells(it).map(([c, r], n) => ({id: it.id + ':' + n, x: it.x + P + c * (SW + G), y: it.y + P + r * (SH + G), c, r, it}));
  }

  // Rows of one kind of furniture, centered, as many per row as fit while
  // keeping the gaps asked for. Spare height is spread between rows.
  function rows(type, count, o) {
    const d = dims({type, rot: o.rot}), minGX = o.gx || 16, minGY = o.gy || 14, aisle = o.aisle || 0;
    const maxPer = Math.max(1, Math.floor((RIGHT - LEFT - aisle - minGX) / (d.w + minGX)));
    let per = Math.min(o.per || maxPer, maxPer, count);
    const fits = p => { const n = Math.ceil(count / p); return n * d.h + (n + 1) * minGY <= BOTTOM - TOP; };
    while (per < maxPer && !fits(per)) per++;
    const n = Math.ceil(count / per);
    const gy = Math.min(o.maxGY || 70, Math.max(minGY, (BOTTOM - TOP - n * d.h) / (n + 1)));
    const items = [];
    for (let row = 0; row < n; row++) {
      const inRow = Math.min(per, count - row * per);
      const split = aisle && inRow > 1 ? Math.ceil(inRow / 2) : inRow;
      const used = inRow * d.w + (aisle && inRow > 1 ? aisle : 0);
      const gx = Math.min(o.maxGX || 120, (RIGHT - LEFT - used) / (inRow + 1));
      const shift = o.stagger && row % 2 ? Math.min(gx, (d.w + gx) / 2) / 2 : 0;
      let x = LEFT + (RIGHT - LEFT - used - (inRow - 1) * gx) / 2 + (row % 2 ? shift : -shift);
      for (let i = 0; i < inRow; i++) {
        if (i === split) x += aisle;
        items.push({type, rot: !!o.rot, x, y: TOP + gy + row * (d.h + gy)});
        x += d.w + gx;
      }
    }
    return items;
  }

  // Single desks along a closed or open path, evenly spaced; returns how many
  // were placed (the path may hold fewer than asked).
  function along(points, count) {
    const d = dims({type: 'single'});
    const seg = [];
    let total = 0;
    // Spacing is measured in desks: a desk takes more room across than front to back.
    for (let i = 1; i < points.length; i++) { const l = Math.max(Math.abs(points[i][0] - points[i - 1][0]) / (d.w + 10), Math.abs(points[i][1] - points[i - 1][1]) / (d.h + 10)); seg.push(l); total += l; }
    const at = t => {
      let s = t * total;
      for (let i = 0; i < seg.length; i++) {
        if (s <= seg[i] || i === seg.length - 1) { const f = seg[i] ? s / seg[i] : 0; return [points[i][0] + (points[i + 1][0] - points[i][0]) * f, points[i][1] + (points[i + 1][1] - points[i][1]) * f]; }
        s -= seg[i];
      }
    };
    const closed = points[0][0] === points[points.length - 1][0] && points[0][1] === points[points.length - 1][1];
    const clear = (a, b) => Math.abs(a[0] - b[0]) >= d.w + 8 || Math.abs(a[1] - b[1]) >= d.h + 8;
    // Largest count whose desks do not touch.
    let fit = count;
    for (; fit > 1; fit--) {
      const c = [];
      for (let i = 0; i < fit; i++) c.push(at(closed ? i / fit : i / (fit - 1)));
      if (c.every((p, i) => c.every((q, j) => i === j || clear(p, q)))) break;
    }
    const out = [];
    for (let i = 0; i < fit; i++) { const [cx, cy] = at(closed ? i / fit : (fit === 1 ? 0.5 : i / (fit - 1))); out.push({type: 'single', x: cx - d.w / 2, y: cy - d.h / 2}); }
    return out;
  }
  function ellipse(cx, cy, rx, ry) {
    const p = [];
    for (let i = 0; i <= 96; i++) { const a = -Math.PI / 2 + i / 96 * 2 * Math.PI; p.push([cx + rx * Math.cos(a), cy + ry * Math.sin(a)]); }
    p[96] = p[0];
    return p;
  }
  function rings(n, outer, inner) {
    const out = along(outer, n);
    return out.length >= n || !inner ? out : out.concat(along(inner, n - out.length));
  }

  // Desks in a U open toward the board: sides along the walls joined by a
  // back row. A second, smaller U sits inside when the class needs it.
  function uShape(n) {
    const d = dims({type: 'single'}), out = [];
    const U = [{l: LEFT + 10, r: RIGHT - 20 - d.w, back: BOTTOM - d.h - 15, side: 6, row: 7},
      {l: LEFT + 10 + d.w + 60, r: RIGHT - 20 - 2 * d.w - 60, back: BOTTOM - 2 * d.h - 60, side: 4, row: 5}];
    let left = n;
    for (const u of U) {
      if (left <= 0) break;
      const cap = 2 * u.side + u.row, take = Math.min(left, cap);
      let a = Math.min(u.side, Math.floor(take * u.side / cap)), b = take - 2 * a;
      while (b > u.row) { a++; b -= 2; }
      if (b < 0) { b += 1; a = (take - b) / 2; }
      for (let k = 0; k < a; k++) {
        const y = u.back - (k + 1) * (d.h + 8);
        out.push({type: 'single', x: u.l, y}, {type: 'single', x: u.r, y});
      }
      if (a * 2 > take) out.pop();
      for (let i = 0; i < b; i++) out.push({type: 'single', x: b === 1 ? (u.l + u.r) / 2 : u.l + i * (u.r - u.l) / (b - 1), y: u.back});
      left -= take;
    }
    return out;
  }

  const LAYOUTS = [
    {id: 'quad', name: 'Tables of 4', make: n => rows('quad', Math.ceil(n / 4), {per: 4, gx: 24, gy: 24})},
    {id: 'tri', name: 'Tables of 3', make: n => rows('tri', Math.ceil(n / 3), {per: 4, gx: 20, gy: 18})},
    {id: 'six', name: 'Tables of 6', make: n => rows('six', Math.ceil(n / 6), {per: 4, rot: true, gx: 24, gy: 30})},
    {id: 'pairs', name: 'Paired rows', make: n => rows('pair', Math.ceil(n / 2), {per: 3, gx: 30, gy: 12, maxGY: 40})},
    {id: 'rows', name: 'Rows', make: n => rows('single', n, {per: 6, gx: 12, gy: 12, aisle: 50, maxGX: 30, maxGY: 40})},
    {id: 'test', name: 'Testing', make: n => rows('single', n, {per: 5, gx: 20, gy: 16, stagger: true, maxGX: 140})},
    {id: 'u', name: 'U-shape', make: uShape},
    {id: 'circle', name: 'Circle', make: n => rings(n, ellipse(W / 2, (TOP + BOTTOM) / 2, 425, 215), ellipse(W / 2, (TOP + BOTTOM) / 2, 275, 125))},
    {id: 'sides', name: 'Two sides', make: n => {
      const per = Math.ceil(n / 2), cols = Math.max(1, Math.ceil(per / 7)), d = dims({type: 'single'}), out = [];
      for (let i = 0; i < n; i++) {
        const side = i < per ? 0 : 1, k = side ? i - per : i, col = Math.floor(k / 7), row = k % 7;
        const x = side ? RIGHT - 20 - d.w - col * (d.w + 12) : LEFT + 10 + col * (d.w + 12);
        out.push({type: 'single', x, y: TOP + 10 + row * (d.h + 10)});
      }
      return cols > 4 ? rows('single', n, {gx: 12}) : out;
    }},
    {id: 'lab', name: 'Lab benches', make: n => rows('row4', Math.ceil(n / 4), {per: 2, gx: 40, gy: 14, maxGY: 50})},
  ];

  function make(id, n) {
    const l = LAYOUTS.find(x => x.id === id) || LAYOUTS[0];
    const items = l.make(Math.max(n, 1)).map(it => ({...it, x: Math.round(it.x), y: Math.round(it.y)}));
    for (const it of items) { const d = dims(it); it.x = Math.max(LEFT, Math.min(RIGHT - d.w, it.x)); it.y = Math.max(TOP - 10, Math.min(BOTTOM - d.h + 10, it.y)); }
    items.push({type: 'desk', x: 800, y: 560}, {type: 'door', x: 0, y: 520});
    return items;
  }

  root.SeatingLayouts = {W, H, SW, SH, G, P, SEATS, LANDMARK, dims, seatsOf, make, list: LAYOUTS.map(l => ({id: l.id, name: l.name}))};
})(typeof window !== 'undefined' ? window : globalThis);
