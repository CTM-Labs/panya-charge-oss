/* panya-charge-oss landing page: EN/ไทย toggle, copy buttons, screenshot lightbox. No dependencies. */
(function () {
  "use strict";

  var ISSUES_URL = "https://github.com/CTM-Labs/panya-charge-oss/issues";

  /* Static allowlist for lightbox full-size images (never assign DOM attribute text to img.src). */
  var SHOTS = {
    status: "assets/webui-status-v041.png",
    device: "assets/ha-device-page.png"
  };

  var T = {
    en: {
      title: "panya-charge-oss · Charge your EV from spare solar with Home Assistant",
      skip: "Skip to content",
      navLabel: "Sections", navHow: "How it works", navScreens: "Screenshots", navInstall: "Install", navAlpha: "Alpha status",
      heroKicker: "Open source · Apache-2.0 · Home Assistant app · LAN-only",
      heroLead: "panya-charge-oss is an open-source OCPP 1.6-J bridge that connects your EV charger to Home Assistant and adjusts the charging current to follow your solar surplus.",
      chipsLabel: "Key facts", chipAdjust: "6–32 A · every 10 s", chipStack: "Go · HA app",
      ctaMyhaSmall: "My Home Assistant", ctaMyha: "Add app repository", ctaRepo: "GitHub Repository",
      heroNote: "Needs the Mosquitto broker app in Home Assistant · Alpha software, please read the status note below",
      logoAlt: "Panya Charge app logo: a green plant with a leaf and a charging plug under a yellow sun",
      flowLabel: "Data flow", flowCharger: "EV charger",
      howKicker: "How it works & safety", howTitle: "Solar surplus in, charging current out",
      howSub: "Every 10 seconds the bridge reads your energy sensors and sets the charger's current limit to match the spare solar.",
      pipeLabel: "How data flows", pipe1t: "EV charger", pipe1s: "OCPP 1.6-J over WebSocket", pipe2s: "Go · Home Assistant app · port 8887", pipe3s: "MQTT Discovery · energy sensors",
      f1t: "OCPP 1.6-J server", f1b: "A built-in WebSocket server on port 8887 acts as the charger's CSMS. Point your charger at:",
      f2t: "Automatic MQTT Discovery", f2b: "Each charger appears in Home Assistant as a device with its sensors and controls, discovered automatically. No manual entity setup.",
      f3t: "Solar-surplus smart charging", f3b: "Reads your grid, solar and consumption sensors and adjusts the charging current every 10 s, within 6–32 A, to use spare solar instead of exporting it.",
      f4t: "Solar Threshold (solar gate)", f4b: "Optional: set a Solar Threshold in Home Assistant. Charging stops while solar production stays below it and starts again when solar recovers. Off by default.",
      copy: "Copy", copied: "Copied", copyFail: "Select & copy", copyEndpoint: "Copy OCPP endpoint", copyRepo: "Copy repository URL",
      copiedLive: "Copied to clipboard",
      safetyT: "Safety & reliability", safetyS: "Defaults that protect the charger's contactor and keep charging predictable when data is missing.",
      s1t: "Contactor cooldown", s1b: "Waits 180 s between start/stop commands so the contactor is not switched too often.",
      s2t: "Stale-data fallback", s2b: "If sensor readings stop updating for 60 s, charging falls back to the safe minimum of 6 A.",
      s3stat: "Manual", s3t: "Manual override", s3b: "Switch a charger to manual mode and set the current yourself, directly from Home Assistant.",
      s4t: "Built-in status UI", s4b: "A read-only status page opens inside Home Assistant via Ingress: OCPP URL, MQTT state, chargers and live readings.",
      shotsKicker: "Screenshots", shotsTitle: "See it in Home Assistant", shotsSub: "Both screenshots show demo data, not a real home. Select an image to enlarge it.",
      demoTag: "Demo data",
      shot1t: "Status page (Ingress)", shot1c: "The read-only status page inside the app: OCPP URL with a copy button, MQTT connection, connected chargers, smart charging readings and the configured energy sensors.",
      shot1Alt: "Add-on status page (demo data): OCPP URL, MQTT connection, a connected demo charger, smart charging readings and energy entity IDs",
      shot2t: "Charger device in Home Assistant", shot2c: "A charger added automatically through MQTT Discovery, with its sensors (power, energy, grid, solar, consumption) and controls (Charging, Charging Mode, Solar Threshold).",
      shot2Alt: "Home Assistant device page for a demo charger (demo data): device info, sensors, and charging controls including Charging Mode and Solar Threshold",
      zoomHint: "Enlarge screenshot", close: "Close",
      instKicker: "Installation", instTitle: "Install in 4 steps", instSub: "Works with the current Home Assistant Apps menu.",
      st1t: "Prepare Mosquitto and add the repository",
      st1b: "Make sure the Mosquitto broker app is installed and running. Then add the panya-charge-oss repository with the My Home Assistant button, or manually in this menu path:",
      menuTR: "Menu (top right)", pathAria: "Settings → Apps → Install app → Menu (top right) → Repositories → Add",
      st2t: "Install and configure panya-charge-oss",
      st2b: "Open Panya Charge OSS from the app store and select Install. In the Configuration tab, set the entity IDs of your grid, solar and consumption sensors, then start the app.",
      st3t: "Point your charger to the bridge",
      st3b: "In your OCPP 1.6-J charger's settings, set the CSMS / OCPP URL to this address, replacing <home-assistant> with the address of your Home Assistant machine on your LAN:",
      st4t: "Check the status and the entities",
      st4b: "Open the Ingress status UI (Open Web UI on the app page) and check that MQTT is connected and the charger is listed. Then confirm the charger device and its entities appear in Home Assistant.",
      alphaTitle: "Please read before installing",
      footTag: "Open-source OCPP 1.6-J bridge for solar EV charging with Home Assistant.", footLinks: "Links",
      footRepo: "GitHub Repository", footBlog: "Blog post", footLicense: "License: Apache-2.0",
      footBy: "Made by CTM Labs · Open source under the Apache-2.0 license"
    },
    th: {
      title: "panya-charge-oss · ชาร์จรถ EV ด้วยไฟโซลาร์ส่วนเกินผ่าน Home Assistant",
      skip: "ข้ามไปที่เนื้อหา",
      navLabel: "ส่วนต่าง ๆ ของหน้า", navHow: "หลักการทำงาน", navScreens: "ภาพหน้าจอ", navInstall: "ติดตั้ง", navAlpha: "สถานะ Alpha",
      heroKicker: "โอเพนซอร์ส · Apache-2.0 · แอปสำหรับ Home Assistant · ใช้ในวง LAN เท่านั้น",
      heroLead: "panya-charge-oss คือตัวเชื่อม OCPP 1.6-J แบบโอเพนซอร์ส ที่ต่อเครื่องชาร์จรถ EV เข้ากับ Home Assistant และปรับกระแสชาร์จให้สอดคล้องกับไฟโซลาร์ที่เหลือใช้",
      chipsLabel: "ข้อมูลสำคัญ", chipAdjust: "6–32 A · ทุก 10 วินาที", chipStack: "Go · แอป HA",
      ctaMyhaSmall: "My Home Assistant", ctaMyha: "เพิ่มคลังแอปใน Home Assistant", ctaRepo: "ดูโค้ดบน GitHub",
      heroNote: "ต้องมีแอป Mosquitto broker ใน Home Assistant · ยังเป็นเวอร์ชัน Alpha กรุณาอ่านหมายเหตุด้านล่าง",
      logoAlt: "โลโก้แอป Panya Charge: ต้นไม้สีเขียวมีใบไม้และหัวปลั๊กชาร์จ อยู่ใต้ดวงอาทิตย์สีเหลือง",
      flowLabel: "การไหลของข้อมูล", flowCharger: "เครื่องชาร์จ EV",
      howKicker: "หลักการทำงานและความปลอดภัย", howTitle: "อ่านไฟโซลาร์ส่วนเกิน แล้วปรับกระแสชาร์จ",
      howSub: "ทุก 10 วินาที ตัวเชื่อมจะอ่านค่าจากเซ็นเซอร์พลังงาน แล้วตั้งขีดจำกัดกระแสของเครื่องชาร์จให้เหมาะกับไฟโซลาร์ที่เหลือ",
      pipeLabel: "การไหลของข้อมูล", pipe1t: "เครื่องชาร์จ EV", pipe1s: "OCPP 1.6-J ผ่าน WebSocket", pipe2s: "Go · แอป Home Assistant · พอร์ต 8887", pipe3s: "MQTT Discovery · เซ็นเซอร์พลังงาน",
      f1t: "เซิร์ฟเวอร์ OCPP 1.6-J", f1b: "มีเซิร์ฟเวอร์ WebSocket ในตัวที่พอร์ต 8887 ทำหน้าที่เป็น CSMS ของเครื่องชาร์จ ตั้งค่าเครื่องชาร์จมาที่:",
      f2t: "MQTT Discovery อัตโนมัติ", f2b: "เครื่องชาร์จแต่ละตัวจะขึ้นเป็นอุปกรณ์ใน Home Assistant พร้อมเซ็นเซอร์และปุ่มควบคุมให้เองโดยอัตโนมัติ ไม่ต้องตั้งค่า entity เอง",
      f3t: "ชาร์จอัจฉริยะตามไฟโซลาร์ส่วนเกิน", f3b: "อ่านค่าเซ็นเซอร์ไฟจากกริด โซลาร์ และการใช้ไฟในบ้าน แล้วปรับกระแสชาร์จทุก 10 วินาที ในช่วง 6–32 A เพื่อใช้ไฟโซลาร์ส่วนเกินแทนการขายคืนกริด",
      f4t: "Solar Threshold (เกณฑ์ไฟโซลาร์)", f4b: "ไม่บังคับ: ตั้งค่า Solar Threshold ใน Home Assistant ได้ เมื่อกำลังผลิตของโซลาร์ต่ำกว่าค่านี้จะหยุดชาร์จ และเริ่มชาร์จใหม่เมื่อโซลาร์กลับมา ค่าเริ่มต้นคือปิดไว้",
      copy: "คัดลอก", copied: "คัดลอกแล้ว", copyFail: "เลือกแล้วคัดลอก", copyEndpoint: "คัดลอก OCPP endpoint", copyRepo: "คัดลอก URL ของ repository",
      copiedLive: "คัดลอกไปยังคลิปบอร์ดแล้ว",
      safetyT: "ความปลอดภัยและความเสถียร", safetyS: "ค่าเริ่มต้นที่ช่วยถนอมคอนแทคเตอร์ของเครื่องชาร์จ และทำให้การชาร์จคาดเดาได้แม้ข้อมูลขาดหาย",
      s1t: "พักคอนแทคเตอร์", s1b: "เว้นระยะ 180 วินาทีระหว่างคำสั่งเริ่ม/หยุดชาร์จ เพื่อไม่ให้คอนแทคเตอร์สลับบ่อยเกินไป",
      s2t: "ลดเหลือ 6 A เมื่อข้อมูลค้าง", s2b: "ถ้าค่าจากเซ็นเซอร์ไม่อัปเดตนาน 60 วินาที ระบบจะลดกระแสชาร์จลงมาที่ค่าต่ำสุดที่ปลอดภัยคือ 6 A",
      s3stat: "Manual", s3t: "สั่งเองได้ (manual override)", s3b: "สลับเครื่องชาร์จเป็นโหมด manual แล้วตั้งกระแสเองได้โดยตรงจาก Home Assistant",
      s4t: "หน้าสถานะในตัว", s4b: "เปิดหน้าสถานะแบบอ่านอย่างเดียวได้ใน Home Assistant ผ่าน Ingress ดู OCPP URL, สถานะ MQTT, เครื่องชาร์จ และค่าที่อ่านได้",
      shotsKicker: "ภาพหน้าจอ", shotsTitle: "หน้าตาเมื่อใช้กับ Home Assistant", shotsSub: "ภาพทั้งสองเป็นข้อมูลจำลอง (Demo data) ไม่ใช่ข้อมูลบ้านจริง กดที่ภาพเพื่อขยาย",
      demoTag: "ข้อมูลจำลอง (Demo data)",
      shot1t: "หน้าสถานะ (Ingress)", shot1c: "หน้าสถานะแบบอ่านอย่างเดียวในแอป แสดง OCPP URL พร้อมปุ่มคัดลอก, การเชื่อมต่อ MQTT, เครื่องชาร์จที่เชื่อมต่อ, ค่าการชาร์จอัจฉริยะ และเซ็นเซอร์พลังงานที่ตั้งไว้",
      shot1Alt: "หน้าสถานะของแอป (ข้อมูลจำลอง): OCPP URL, การเชื่อมต่อ MQTT, เครื่องชาร์จตัวอย่างที่เชื่อมต่อ, ค่าการชาร์จอัจฉริยะ และ energy entity ID",
      shot2t: "อุปกรณ์เครื่องชาร์จใน Home Assistant", shot2c: "เครื่องชาร์จที่ถูกเพิ่มอัตโนมัติผ่าน MQTT Discovery พร้อมเซ็นเซอร์ (กำลังไฟ พลังงาน กริด โซลาร์ การใช้ไฟ) และส่วนควบคุม (Charging, Charging Mode, Solar Threshold)",
      shot2Alt: "หน้าอุปกรณ์ของเครื่องชาร์จตัวอย่างใน Home Assistant (ข้อมูลจำลอง): ข้อมูลอุปกรณ์ เซ็นเซอร์ และส่วนควบคุมการชาร์จ รวมถึง Charging Mode และ Solar Threshold",
      zoomHint: "ขยายภาพหน้าจอ", close: "ปิด",
      instKicker: "การติดตั้ง", instTitle: "ติดตั้งใน 4 ขั้นตอน", instSub: "ใช้ได้กับเมนู Apps ของ Home Assistant เวอร์ชันล่าสุด",
      st1t: "เตรียม Mosquitto และเพิ่ม repository",
      st1b: "ตรวจสอบว่าติดตั้งและเปิดใช้แอป Mosquitto broker แล้ว จากนั้นเพิ่ม repository ของ panya-charge-oss ด้วยปุ่ม My Home Assistant หรือเพิ่มเองตามเมนูนี้:",
      menuTR: "Menu (มุมขวาบน)", pathAria: "Settings → Apps → Install app → Menu (มุมขวาบน) → Repositories → Add",
      st2t: "ติดตั้งและตั้งค่า panya-charge-oss",
      st2b: "เปิด Panya Charge OSS จากคลังแอป แล้วกด Install จากนั้นไปที่แท็บ Configuration เพื่อตั้ง entity ID ของเซ็นเซอร์กริด โซลาร์ และการใช้ไฟ แล้วเริ่มการทำงานของแอป",
      st3t: "ตั้งค่าเครื่องชาร์จให้ต่อกับตัวเชื่อม",
      st3b: "ในการตั้งค่าเครื่องชาร์จ OCPP 1.6-J ให้ตั้ง CSMS / OCPP URL เป็นที่อยู่นี้ โดยแทน <home-assistant> ด้วยที่อยู่ของเครื่อง Home Assistant ในวง LAN ของคุณ:",
      st4t: "ตรวจสอบสถานะและ entity",
      st4b: "เปิดหน้าสถานะผ่าน Ingress (ปุ่ม Open Web UI ในหน้าแอป) แล้วตรวจว่า MQTT เชื่อมต่อแล้วและมีเครื่องชาร์จอยู่ในรายการ จากนั้นตรวจว่าอุปกรณ์เครื่องชาร์จและ entity ต่าง ๆ ปรากฏใน Home Assistant",
      alphaTitle: "อ่านก่อนติดตั้ง",
      footTag: "ตัวเชื่อม OCPP 1.6-J แบบโอเพนซอร์ส สำหรับชาร์จรถ EV ด้วยโซลาร์ผ่าน Home Assistant", footLinks: "ลิงก์",
      footRepo: "Repository บน GitHub", footBlog: "บทความในบล็อก", footLicense: "สัญญาอนุญาต Apache-2.0",
      footBy: "พัฒนาโดย CTM Labs · โอเพนซอร์สภายใต้สัญญาอนุญาต Apache-2.0"
    }
  };

  /* Rich copy built with DOM APIs only (textContent / createElement). Parts: text | strong | span | a. */
  var RICH = {
    en: {
      heroTitle: [
        { type: "text", value: "Charge your EV with " },
        { type: "span", className: "hl", value: "spare solar" }
      ],
      al1: [
        { type: "strong", value: "Running at home:" },
        { type: "text", value: " the author is running this alpha at home on an ABB Terra AC charger. Other charger models are not tested yet." }
      ],
      al2: [
        { type: "strong", value: "LAN-only:" },
        { type: "text", value: " there is no authentication or TLS. " },
        { type: "strong", value: "Do not expose port 8887 to the internet." }
      ],
      al3: [
        { type: "strong", value: "Requires the Mosquitto broker app" },
        { type: "text", value: " installed and running in Home Assistant." }
      ],
      al4: [
        { type: "text", value: "Tried it with another OCPP 1.6-J charger? Please share your results on " },
        { type: "a", href: ISSUES_URL, value: "GitHub Issues" },
        { type: "text", value: "." }
      ]
    },
    th: {
      heroTitle: [
        { type: "text", value: "ชาร์จรถ EV ด้วย" },
        { type: "span", className: "hl", value: "ไฟโซลาร์ส่วนเกิน" }
      ],
      al1: [
        { type: "strong", value: "ใช้งานจริงที่บ้าน:" },
        { type: "text", value: " ผู้พัฒนาใช้งานเวอร์ชัน Alpha นี้อยู่จริงที่บ้านกับเครื่องชาร์จ ABB Terra AC ส่วนเครื่องชาร์จรุ่นอื่นยังไม่ได้ทดสอบ" }
      ],
      al2: [
        { type: "strong", value: "ใช้ในวง LAN เท่านั้น:" },
        { type: "text", value: " ไม่มีระบบยืนยันตัวตนและไม่มี TLS " },
        { type: "strong", value: "ห้ามเปิด port 8887 ออกเน็ต" }
      ],
      al3: [
        { type: "strong", value: "ต้องมีแอป Mosquitto broker" },
        { type: "text", value: " ติดตั้งและทำงานอยู่ใน Home Assistant" }
      ],
      al4: [
        { type: "text", value: "ลองใช้กับเครื่องชาร์จ OCPP 1.6-J รุ่นอื่นแล้วใช่ไหม มาเล่าผลให้ฟังได้ที่ " },
        { type: "a", href: ISSUES_URL, value: "GitHub Issues" }
      ]
    }
  };

  var KEY = "pco-lang";
  var current = "en";

  function hasOwn(obj, key) {
    return Object.prototype.hasOwnProperty.call(obj, key);
  }

  function readStored() { try { return localStorage.getItem(KEY); } catch (e) { return null; } }
  function store(l) { try { localStorage.setItem(KEY, l); } catch (e) {} }

  function initialLang() {
    var q = null;
    try { q = new URLSearchParams(location.search).get("lang"); } catch (e) {}
    if (q === "th" || q === "en") { store(q); return q; }
    var s = readStored();
    return s === "th" ? "th" : "en";
  }

  function clearChildren(el) {
    while (el.firstChild) el.removeChild(el.firstChild);
  }

  function setRichContent(el, parts) {
    clearChildren(el);
    if (!parts || !parts.length) return;
    for (var i = 0; i < parts.length; i++) {
      var p = parts[i];
      if (!p || !p.type) continue;
      if (p.type === "text") {
        el.appendChild(document.createTextNode(p.value || ""));
      } else if (p.type === "strong") {
        var strong = document.createElement("strong");
        strong.textContent = p.value || "";
        el.appendChild(strong);
      } else if (p.type === "span") {
        var span = document.createElement("span");
        if (p.className) span.className = p.className;
        span.textContent = p.value || "";
        el.appendChild(span);
      } else if (p.type === "a") {
        var a = document.createElement("a");
        a.href = p.href || ISSUES_URL;
        a.target = "_blank";
        a.rel = "noopener";
        a.textContent = p.value || "";
        el.appendChild(a);
      }
    }
  }

  function apply(lang) {
    current = lang === "th" ? "th" : "en";
    var t = T[current];
    var rich = RICH[current];
    var root = document.documentElement;
    root.lang = current;
    root.classList.remove("pre-th");
    document.title = t.title;
    document.querySelectorAll("[data-i18n]").forEach(function (el) {
      var k = el.getAttribute("data-i18n");
      if (k && hasOwn(t, k)) el.textContent = t[k];
    });
    document.querySelectorAll("[data-i18n-html]").forEach(function (el) {
      var k = el.getAttribute("data-i18n-html");
      if (k && hasOwn(rich, k)) setRichContent(el, rich[k]);
    });
    document.querySelectorAll("[data-i18n-alt]").forEach(function (el) {
      var k = el.getAttribute("data-i18n-alt");
      if (k && hasOwn(t, k)) el.setAttribute("alt", t[k]);
    });
    document.querySelectorAll("[data-i18n-aria]").forEach(function (el) {
      var k = el.getAttribute("data-i18n-aria");
      if (k && hasOwn(t, k)) el.setAttribute("aria-label", t[k]);
    });
    document.querySelectorAll(".shot-btn").forEach(function (b) {
      var img = b.querySelector("img");
      b.setAttribute("aria-label", t.zoomHint + ": " + (img ? img.getAttribute("alt") : ""));
    });
    document.querySelectorAll(".copy").forEach(function (b) { if (!b.classList.contains("done")) b.textContent = t.copy; });
    document.querySelectorAll(".lang button").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b.getAttribute("data-lang") === current));
    });
    syncLightboxCaption();
  }

  /* Language buttons */
  document.querySelectorAll(".lang button").forEach(function (b) {
    b.addEventListener("click", function () {
      var l = b.getAttribute("data-lang");
      store(l);
      apply(l);
      try {
        var url = new URL(location.href);
        if (url.searchParams.has("lang")) { url.searchParams.set("lang", l); history.replaceState(null, "", url); }
      } catch (e) {}
    });
  });

  /* Copy buttons */
  function fallbackCopy(text) {
    var ta = document.createElement("textarea");
    ta.value = text; ta.setAttribute("readonly", ""); ta.style.position = "fixed"; ta.style.opacity = "0";
    document.body.appendChild(ta); ta.select();
    var ok = false; try { ok = document.execCommand("copy"); } catch (e) {}
    document.body.removeChild(ta); return ok;
  }
  document.querySelectorAll(".copy").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var text = btn.getAttribute("data-copy") || "";
      var done = function (ok) {
        var t = T[current];
        btn.textContent = ok ? t.copied : t.copyFail;
        btn.classList.toggle("done", ok);
        var live = document.getElementById("live");
        if (live) live.textContent = ok ? t.copiedLive : "";
        clearTimeout(btn._timer);
        btn._timer = setTimeout(function () { btn.classList.remove("done"); btn.textContent = T[current].copy; }, 1800);
      };
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(function () { done(true); }, function () { done(fallbackCopy(text)); });
      } else { done(fallbackCopy(text)); }
    });
  });

  /* Lightbox */
  var lb = document.getElementById("lightbox");
  var lbImg = document.getElementById("lb-img");
  var lbText = document.getElementById("lb-text");
  var opener = null;
  var currentShot = null;

  function syncLightboxCaption() {
    if (!currentShot || !lbText) return;
    var fig = currentShot.closest("figure");
    var strong = fig && fig.querySelector("figcaption strong");
    lbText.textContent = strong ? strong.textContent : "";
  }
  document.querySelectorAll(".shot-btn").forEach(function (b) {
    b.addEventListener("click", function () {
      if (!lb || !lbImg) return;
      var shotId = b.getAttribute("data-shot");
      if (!shotId || !hasOwn(SHOTS, shotId)) return;
      var img = b.querySelector("img");
      currentShot = b; opener = b;
      lbImg.src = SHOTS[shotId];
      lbImg.alt = img ? img.getAttribute("alt") : "";
      syncLightboxCaption();
      if (typeof lb.showModal === "function") lb.showModal(); else lb.setAttribute("open", "");
      document.body.style.overflow = "hidden";
      var c = lb.querySelector(".lb-close"); if (c) c.focus();
    });
  });
  function closeLb() {
    if (!lb || !lb.open) return;
    if (typeof lb.close === "function") lb.close(); else lb.removeAttribute("open");
  }
  if (lb) {
    lb.querySelector(".lb-close").addEventListener("click", closeLb);
    lb.addEventListener("click", function (e) { if (e.target === lb || e.target.classList.contains("lb-in")) closeLb(); });
    lb.addEventListener("close", function () {
      document.body.style.overflow = "";
      if (lbImg) lbImg.removeAttribute("src");
      if (opener) opener.focus();
    });
    lb.addEventListener("cancel", function () { document.body.style.overflow = ""; });
  }

  apply(initialLang());
})();
