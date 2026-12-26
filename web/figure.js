/* Copyright 2026 Khan Waseem · SPDX-License-Identifier: Apache-2.0 */
/**
 * Confluence: the start-page figure. Nineteen event plates from three logs
 * stand along a time axis; the three lanes run together until every plate is
 * in single file, in time order. That is what "Merge logs" does. The pointer
 * picks the event nearest in time: it rises, and the meeting point moves back
 * to it. Drawn to the rules of the Hairline skill, on its unchanged engine
 * (vendor/hairline.js, MIT). app.js supplies the host, hairline().
 */
const {
  Cam, clamp, facing, fit, prism, proj, rings, unproj, spring, stepS, open: line,
  mk, pointer, put, register, disposer, solid,
} = HL;

const STEP = 8.6, LEN = 18 * STEP, GAP = 25, WIDE = 9, THICK = 2.4, LIFT = 13, REST = 0.62 * LEN, MARK = 13;
const LANE = [0, 2, 1, 0, 1, 2, 2, 0, 1, 0, 2, 1, 1, 0, 2, 1, 0, 2, 1];
const TALL = [15, 22, 12, 25, 18, 14, 27, 13, 21, 17, 24, 13, 19, 34, 16, 23, 14, 20, 26];

function mount({ stage, svg, read }, value) {
  const bag = disposer(), C = Cam(45, 0.5, 1.5);
  fit(C, [[-12, -GAP - 16, -4], [LEN + 12, GAP + 16, -4], [LEN + 12, -GAP - 16, -4], [-12, GAP + 16, -4], [0, -GAP, 27 + LIFT]], 200, 166);
  const P = proj(C), front = facing(C);
  let ease = value, over = -1;
  const meet = spring(REST, { eps: 0.05 });
  // How far a lane still is from the shared one at time x: 1 apart, 0 merged.
  const apart = (x) => { const u = clamp((meet.x - x) / ease, 0, 1); return u * u * (3 - 2 * u); };

  const g = mk("g", {}, svg);
  const [outer, crease] = rings(-12, -GAP - 16, LEN + 12, GAP + 16, 11, 2);
  put(solid(g), prism(P, front, outer, crease, -4, 0));
  const lanes = [0, 1, 2].map(() => mk("path", { class: "nf" }, g));
  // Plates are thin across the time axis, so ordering by time is also back to front.
  const plates = LANE.map((lane, i) => ({ lane, x: i * STEP, h: TALL[i], up: spring(0), el: solid(g) }));

  function draw() {
    lanes.forEach((el, k) => {
      const pts = [];
      for (let x = -6; x <= LEN + 6; x += 3) pts.push(P(x, (k - 1) * GAP * apart(x), 0));
      el.setAttribute("d", line(pts));
    });
    for (const p of plates) {
      const y = (p.lane - 1) * GAP * apart(p.x), z = p.up.x;
      const [r, c] = rings(p.x - THICK / 2, y - WIDE, p.x + THICK / 2, y + WIDE, 1.1, 0.5);
      put(p.el, prism(P, front, r, c, z, z + p.h));
    }
  }
  const mark = () => plates.forEach((p, i) => p.el.sil.classList.toggle("hi", i === (over < 0 ? MARK : over)));
  mark();

  const loop = register(stage, (dt) => {
    let moving = stepS(meet, dt);
    for (const p of plates) if (stepS(p.up, dt)) moving = true;
    draw();
    return moving;
  });
  bag.add(loop.unregister);

  function aim(i) {
    if (i === over) return;
    over = i;
    meet.t = i < 0 ? REST : Math.min(REST, plates[i].x);
    plates.forEach((p, k) => { p.up.t = k === i ? LIFT : 0; });
    mark();
    read.textContent = i < 0 ? "rest" : `event ${i + 1} · log ${plates[i].lane + 1}`;
    loop.wake();
  }
  // Time comes from the ground plane, which never moves.
  bag.add(pointer(stage, {
    move: (p) => aim(clamp(Math.round(unproj(C, p[0], p[1], 0)[0] / STEP), 0, plates.length - 1)),
    leave: () => aim(-1),
  }));
  bag.add(() => svg.replaceChildren());
  return { set: (v) => { ease = v; loop.wake(); draw(); }, destroy: bag.dispose };
}

hairline({
  name: "confluence",
  means: "Events from three logs run together into one timeline; the pointer picks one and the lanes meet at it.",
  rules: [1, 3, 5, 9],
  range: [40, 78, 110],
  tour: [[150, 120], [215, 165], [270, 205], null],
  mount,
});
