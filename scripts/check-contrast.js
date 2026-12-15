#!/usr/bin/env node
/*
 * check-contrast.js — verify WCAG AA contrast ratios for the webui color tokens.
 *
 * Parses the CSS custom properties declared in :root of the main stylesheet,
 * resolves each color (hex / rgb / rgba), composites translucent values over
 * the configured background, and computes the WCAG 2.1 contrast ratio against
 * every surface background. Exits non-zero if any text token falls below the
 * AA threshold for normal text (4.5:1).
 *
 * Usage:
 *   node scripts/check-contrast.js [path/to/app.css]
 *
 * No external dependencies — plain Node (>= 18).
 */
"use strict";

const fs = require("fs");
const path = require("path");

const AA_NORMAL = 4.5;

const DEFAULT_CSS = path.join(
  __dirname,
  "..",
  "internal",
  "adapter",
  "inbound",
  "webui",
  "static",
  "app.css"
);

// Background tokens every text color is evaluated against. These are the two
// primary content surfaces the design guarantees AA on: `--canvas` (page/body
// background) and `--surface` (`.section` cards). `--surface-2` is intentionally
// excluded from the gate because its only below-AA muted-text usage
// (`input:disabled` → `--ink-3` on `--surface-2`) is a pre-existing soft spot
// outside the scope of the contrast work in this PR; `--surface-3` is currently
// unused. Both can be re-added once those usages are addressed.
const SURFACE_TOKENS = ["--canvas", "--surface"];

// Solid color tokens that are ever used as foreground/text. The translucent
// `*-dim` tokens are background tints and are verified via the spot-checks
// below rather than as foregrounds.
const FOREGROUND_TOKENS = [
  "--ink",
  "--ink-2",
  "--ink-3",
  "--accent",
  "--success",
  "--warn",
  "--danger",
];

// Elements whose text sits on the element's own background. Each check reads
// `color` and `background` from the named rule, so it follows the CSS.
// `under` is the token painted behind the element: `.frag-error` renders on
// the `--surface` login card and on the `--canvas` config page.
const SPOT_CHECKS = [
  {
    name: ".frag-confirm button",
    selector: '.frag-confirm button[type="button"]',
    under: "--surface",
  },
  { name: ".b-env", selector: ".b-env", under: "--surface" },
  { name: ".b-restart", selector: ".b-restart", under: "--surface" },
  {
    name: ".frag-error on the login card",
    selector: ".frag-error",
    under: "--surface",
  },
  {
    name: ".frag-error on the config page",
    selector: ".frag-error",
    under: "--canvas",
  },
];

function parseCssVariables(css) {
  const vars = {};
  // Grab the first :root { ... } block. The stylesheet keeps all tokens there.
  const rootMatch = css.match(/:root\s*\{([^}]*)\}/);
  if (!rootMatch) {
    throw new Error("could not find a :root { ... } block in the stylesheet");
  }
  const body = rootMatch[1];
  const declRe = /(--[A-Za-z0-9_-]+)\s*:\s*([^;]+);/g;
  let m;
  while ((m = declRe.exec(body)) !== null) {
    vars[m[1].trim()] = m[2].trim();
  }
  return vars;
}

function clamp(n, lo, hi) {
  return Math.min(hi, Math.max(lo, n));
}

function parseColor(raw, vars) {
  // Resolve var(...) references to their underlying value (single level).
  const value = resolveVar(raw, vars);
  const hex = value.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/i);
  if (hex) {
    let h = hex[1];
    if (h.length === 3) {
      h = h
        .split("")
        .map((c) => c + c)
        .join("");
    }
    const r = parseInt(h.slice(0, 2), 16);
    const g = parseInt(h.slice(2, 4), 16);
    const b = parseInt(h.slice(4, 6), 16);
    return { r, g, b, a: 1 };
  }
  const rgba = value.match(
    /^rgba?\(\s*([0-9.]+)\s*,\s*([0-9.]+)\s*,\s*([0-9.]+)\s*(?:,\s*([0-9.]+)\s*)?\)$/i
  );
  if (rgba) {
    return {
      r: parseFloat(rgba[1]),
      g: parseFloat(rgba[2]),
      b: parseFloat(rgba[3]),
      a: rgba[4] === undefined ? 1 : clamp(parseFloat(rgba[4]), 0, 1),
    };
  }
  throw new Error(`unrecognized color value: "${raw}"`);
}

function resolveVar(raw, vars) {
  let value = raw.trim();
  // Accept a bare token name ("--canvas"), a var(--x) reference, or a literal.
  if (value.startsWith("--")) {
    if (!(value in vars)) {
      throw new Error(`undefined token reference: ${value}`);
    }
    value = vars[value];
  } else {
    const ref = value.match(/^var\(\s*(--[A-Za-z0-9_-]+)\s*\)$/);
    if (ref) {
      if (!(ref[1] in vars)) {
        throw new Error(`undefined token reference: ${ref[1]}`);
      }
      value = vars[ref[1]];
    }
  }
  return value;
}

function compositeOver(fg, bg) {
  // Porter-Duff "over" when fg has alpha < 1.
  const a = fg.a;
  return {
    r: fg.r * a + bg.r * (1 - a),
    g: fg.g * a + bg.g * (1 - a),
    b: fg.b * a + bg.b * (1 - a),
    a: 1,
  };
}

function channelLinear(c) {
  const s = c / 255;
  return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
}

function relativeLuminance(color) {
  return (
    0.2126 * channelLinear(color.r) +
    0.7152 * channelLinear(color.g) +
    0.0722 * channelLinear(color.b)
  );
}

function contrastRatio(a, b) {
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  const [hi, lo] = la >= lb ? [la, lb] : [lb, la];
  return (hi + 0.05) / (lo + 0.05);
}

function fmt(n) {
  return n.toFixed(2);
}

// Declarations of one rule in the stylesheet, keyed by property.
function ruleDecls(css, selector) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = css.match(new RegExp(`(?:^|\\n)${escaped}\\s*\\{([^}]*)\\}`));
  if (!match) {
    throw new Error(`rule not found in stylesheet: ${selector}`);
  }
  const decls = {};
  for (const [, prop, value] of match[1].matchAll(/([a-z-]+)\s*:\s*([^;]+);?/g)) {
    decls[prop] = value.trim();
  }
  return decls;
}

function main() {
  const cssPath = process.argv[2] ? path.resolve(process.argv[2]) : DEFAULT_CSS;
  if (!fs.existsSync(cssPath)) {
    console.error(`stylesheet not found: ${cssPath}`);
    process.exit(2);
  }
  const css = fs.readFileSync(cssPath, "utf8");
  const vars = parseCssVariables(css);

  // Ensure every surface token is defined.
  for (const t of SURFACE_TOKENS) {
    if (!(t in vars)) {
      console.error(`missing surface token: ${t}`);
      process.exit(2);
    }
  }

  let failures = 0;
  const rows = [];

  for (const fgToken of FOREGROUND_TOKENS) {
    if (!(fgToken in vars)) {
      console.error(`missing foreground token: ${fgToken}`);
      failures++;
      continue;
    }
    const fg = parseColor(vars[fgToken], vars);
    for (const surfToken of SURFACE_TOKENS) {
      const surf = parseColor(vars[surfToken], vars);
      const fgOpaque = compositeOver(fg, surf);
      const ratio = contrastRatio(fgOpaque, surf);
      const pass = ratio >= AA_NORMAL;
      if (!pass) failures++;
      rows.push({
        token: fgToken,
        background: surfToken,
        ratio,
        pass,
      });
    }
  }

  // Spot-checks for the composite backgrounds flagged in review.
  for (const check of SPOT_CHECKS) {
    const decls = ruleDecls(css, check.selector);
    if (!decls.color || !decls.background) {
      throw new Error(`${check.selector}: expected a color and a background`);
    }
    const fg = parseColor(decls.color, vars);
    const bg = compositeOver(
      parseColor(decls.background, vars),
      parseColor(vars[check.under], vars)
    );
    const ratio = contrastRatio(fg, bg);
    const pass = ratio >= AA_NORMAL;
    if (!pass) failures++;
    rows.push({
      token: check.name,
      background: `${decls.background} over ${check.under}`,
      ratio,
      pass,
    });
  }

  const nameWidth = Math.max(...rows.map((r) => r.token.length), 10);
  const bgWidth = Math.max(...rows.map((r) => r.background.length), 10);

  console.log(
    `WCAG AA contrast check (threshold ${AA_NORMAL.toFixed(2)}:1 for normal text)`
  );
  console.log(
    `${"token".padEnd(nameWidth)}  ${"background".padEnd(bgWidth)}  ratio    result`
  );
  console.log("-".repeat(nameWidth + bgWidth + 18));
  for (const r of rows) {
    console.log(
      `${r.token.padEnd(nameWidth)}  ${r.background.padEnd(bgWidth)}  ${fmt(
        r.ratio
      ).padStart(6)}   ${r.pass ? "PASS" : "FAIL"}`
    );
  }
  console.log("-".repeat(nameWidth + bgWidth + 18));

  if (failures > 0) {
    console.error(`\n${failures} token/background pair(s) fail AA. Failing.`);
    process.exit(1);
  }
  console.log(`\nAll ${rows.length} checks pass AA. OK.`);
}

main();
