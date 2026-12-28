"use strict";

(() => {
  const storageKey = "meta-home-theme";
  const buttons = [...document.querySelectorAll("[data-theme-choice]")];

  function currentTheme() {
    const value = document.documentElement.getAttribute("data-theme");
    return value === "light" || value === "dark" ? value : "auto";
  }

  function applyTheme(theme) {
    const next = theme === "light" || theme === "dark" ? theme : "auto";
    document.documentElement.setAttribute("data-theme", next);
    try {
      localStorage.setItem(storageKey, next);
    } catch {
      // The page still follows the choice for this visit.
    }
    for (const button of buttons) {
      const selected = button.dataset.themeChoice === next;
      button.setAttribute("aria-checked", String(selected));
      button.tabIndex = selected ? 0 : -1;
    }
  }

  applyTheme(currentTheme());
  for (const button of buttons) {
    button.addEventListener("click", () => applyTheme(button.dataset.themeChoice));
    button.addEventListener("keydown", (event) => {
      if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) return;
      event.preventDefault();
      const index = buttons.indexOf(button);
      let next = index;
      if (event.key === "Home") next = 0;
      else if (event.key === "End") next = buttons.length - 1;
      else if (event.key === "ArrowRight" || event.key === "ArrowDown") next = (index + 1) % buttons.length;
      else next = (index - 1 + buttons.length) % buttons.length;
      applyTheme(buttons[next].dataset.themeChoice);
      buttons[next].focus();
    });
  }
})();


(() => {
  const editor = document.getElementById("editor");
  const deviceTable = document.getElementById("device-table");
  const deviceRows = document.getElementById("device-rows");
  const noDevices = document.getElementById("no-devices");
  const deviceFilter = document.getElementById("device-filter");
  const filterEmpty = document.getElementById("device-filter-empty");
  const filterWrap = document.getElementById("device-filter-wrap");
  const deviceCount = document.getElementById("device-count");
  const catalogInput = document.getElementById("catalog");
  const status = document.getElementById("status");
  const fileInput = document.getElementById("import-file");
  const builderPanel = document.getElementById("builder-panel");
  const jsonPanel = document.getElementById("json-panel");
  const settingsPanel = document.getElementById("settings-panel");
  const builderTab = document.getElementById("builder-tab");
  const jsonTab = document.getElementById("json-tab");
  const settingsTab = document.getElementById("settings-tab");
  let catalog = null;
  let unmanagedActions = {};
  let mode = "builder";
  let dirty = false;
  let nextDeviceId = 1;

  function icon(name) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "icon");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("focusable", "false");
    const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
    use.setAttribute("href", `#i-${name}`);
    svg.append(use);
    return svg;
  }

  function setIconName(svg, name) {
    const use = svg?.querySelector("use");
    if (use) use.setAttribute("href", `#i-${name}`);
  }

  function syncTabStops() {
    const items = [...deviceRows.children];
    const visible = items.filter((row) => !row.hidden);
    const selected = visible.find((row) => row.getAttribute("aria-selected") === "true");
    const current = selected || visible[0] || null;
    for (const row of items) row.tabIndex = row === current ? 0 : -1;
  }

  function applyFilter() {
    const query = deviceFilter.value.trim().toLowerCase();
    let visible = 0;
    for (const row of deviceRows.children) {
      const haystack = `${row.dataset.name || ""} ${row.dataset.target || ""} ${row.dataset.echo || ""}`.toLowerCase();
      const show = query === "" || haystack.includes(query);
      row.hidden = !show;
      if (show) visible += 1;
    }
    filterEmpty.hidden = visible !== 0 || deviceCards().length === 0;
    syncTabStops();
  }

  function deviceCards() {
    return [...deviceRows.querySelectorAll(":scope > .device-card")];
  }

  function selectDevice(card, options = {}) {
    if (!card) return;
    for (const other of deviceCards()) {
      other.setAttribute("aria-selected", String(other === card));
    }
    syncTabStops();
    if (options.revealEditor) {
      const drawer = card.querySelector(".phrase-drawer");
      const toggle = card.querySelector(".phrases-toggle");
      if (drawer) drawer.hidden = false;
      if (toggle) toggle.setAttribute("aria-expanded", "true");
      card.scrollIntoView({ block: "nearest" });
    }
    if (options.focusRow) {
      const field = card.querySelector('[data-field="label"]');
      (field || card).focus({ preventScroll: true });
    }
  }

  const headers = () => ({
    "Content-Type": "application/json",
  });

  function setStatus(message, tone = "") {
    status.textContent = message;
    if (tone) status.dataset.tone = tone;
    else delete status.dataset.tone;
  }

  async function responseError(response) {
    try {
      const body = await response.json();
      return body.error?.message || `Request failed (${response.status}).`;
    } catch {
      return `Request failed (${response.status}).`;
    }
  }

  function clone(value) {
    return JSON.parse(JSON.stringify(value));
  }

  function normalize(value) {
    return value.trim().replace(/\s+/g, " ").toLowerCase();
  }

  function slugify(value) {
    return value.normalize("NFKD")
      .replace(/[\u0300-\u036f]/g, "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "_")
      .replace(/^_+|_+$/g, "");
  }

  const physicalVerbs = ["lock", "unlock", "open", "close"];
  const builderVerbs = ["on", "off", "lock", "unlock", "open", "close"];

  function defaultPhrases(label, operation) {
    const name = label.trim().toLowerCase();
    if (!name) return [];
    if (operation === "on" || operation === "off") {
      return [
        `turn ${operation} ${name}`,
        `turn ${operation} the ${name}`,
        `turn ${name} ${operation}`,
        `turn the ${name} ${operation}`,
        `${name} ${operation}`,
      ];
    }
    return [
      `${operation} ${name}`,
      `${operation} the ${name}`,
      `${name} ${operation}`,
      `the ${name} ${operation}`,
    ];
  }

  function targetNameFor(action, operation) {
    const pattern = operation === "on" || operation === "off"
      ? `^turn ${operation}\\s+(.+)$`
      : `^${operation}\\s+(.+)$`;
    const match = action.target.match(new RegExp(pattern, "i"));
    return match ? match[1].trim() : "";
  }

  function labelFor(action, operation) {
    const pattern = operation === "on" || operation === "off"
      ? `^turn\\s+(.+)\\s+${operation}$`
      : `^${operation}\\s+(.+)$`;
    const match = action.description.match(new RegExp(pattern, "i"));
    return match ? match[1].trim() : "";
  }

  function catalogToBuilder(value) {
    const verbs = ["on", "off", "lock", "unlock", "open", "close"];
    const groupsByPrefix = new Map();
    const actions = value.actions;
    for (const [id, action] of Object.entries(actions)) {
      const match = id.match(/^(.*)_(on|off|lock|unlock|open|close)$/);
      if (!match || !match[1]) continue;
      const group = groupsByPrefix.get(match[1]) || {};
      group[match[2]] = { id, action };
      groupsByPrefix.set(match[1], group);
    }

    const groups = [];
    const managed = new Set();
    for (const [prefix, parts] of groupsByPrefix) {
      const present = verbs.filter((verb) => parts[verb]);
      if (present.length === 0) continue;
      const names = present.map((verb) => targetNameFor(parts[verb].action, verb));
      if (names.some((name) => !name)) continue;
      if (!names.every((name) => normalize(name) === normalize(names[0]))) continue;
      const devices = present.map((verb) => normalize(parts[verb].action.device || ""));
      if (!devices.every((device) => device === devices[0])) continue;
      const labels = present.map((verb) => labelFor(parts[verb].action, verb)).filter(Boolean);
      if (labels.length > 0 && !labels.every((label) => normalize(label) === normalize(labels[0]))) continue;

      const operationState = (verb) => {
        const entry = parts[verb];
        if (!entry) return { enabled: false, phrases: [], auto: false };
        return {
          enabled: Boolean(entry.action.enabled),
          phrases: entry.action.phrases || [],
          auto: false,
        };
      };
      groups.push({
        label: labels[0] || names[0],
        prefix,
        targetName: names[0],
        echo: parts[present[0]].action.device || "",
        on: operationState("on"),
        off: operationState("off"),
        lock: operationState("lock"),
        unlock: operationState("unlock"),
        open: operationState("open"),
        close: operationState("close"),
        autoPrefix: false,
      });
      for (const verb of present) managed.add(parts[verb].id);
    }

    const otherActions = Object.create(null);
    for (const [id, action] of Object.entries(actions)) {
      if (!managed.has(id)) otherActions[id] = action;
    }
    return { groups, otherActions };
  }

  function markDirty() {
    dirty = true;
    setStatus("Unsaved changes.", "alert");
  }

  function appendOperation(parent, operation, label, phrases, existingEnabled) {
    const section = document.createElement("section");
    section.className = "operation";

    const enabled = existingEnabled || document.createElement("input");
    if (!existingEnabled) {
      enabled.type = "checkbox";
      enabled.checked = Boolean(phrases.enabled);
      enabled.dataset.enabled = operation;
      const toggleLabel = document.createElement("label");
      toggleLabel.className = "toggle";
      toggleLabel.append(enabled, document.createTextNode(label));
      section.append(toggleLabel);
    } else {
      const title = document.createElement("h3");
      title.className = "section-label";
      const icons = { on: "power", off: "moon", lock: "lock", unlock: "unlock", open: "door-open", close: "door" };
      title.append(icon(icons[operation] || "hash"), document.createTextNode(label));
      section.append(title);
    }

    const idText = document.createElement("p");
    idText.className = "hint";
    const idCode = document.createElement("code");
    idCode.dataset.actionId = operation;
    idText.append(idCode);
    section.append(idText);

    const phraseInput = document.createElement("textarea");
    phraseInput.dataset.phrases = operation;
    phraseInput.rows = 5;
    phraseInput.setAttribute("aria-label", `${label} voice phrases, one per line`);
    phraseInput.value = (phrases.phrases || []).join("\n");
    phraseInput.dataset.auto = phrases.auto ? "true" : "false";
    phraseInput.placeholder = "One phrase per line";
    section.append(phraseInput);
    parent.append(section);
    return phraseInput;
  }

  function renderGroup(group) {
    const deviceId = String(nextDeviceId++);
    const card = document.createElement("article");
    card.className = "device-card";
    card.dataset.deviceId = deviceId;
    card.setAttribute("role", "listitem");
    card.tabIndex = -1;

    const name = document.createElement("input");
    name.type = "text";
    name.maxLength = 100;
    name.required = true;
    name.dataset.field = "label";
    name.value = group.label || "";
    name.placeholder = "Spoken name";
    name.setAttribute("aria-label", "Spoken name");

    const target = document.createElement("input");
    target.type = "text";
    target.maxLength = 160;
    target.required = true;
    target.dataset.field = "target";
    target.value = group.targetName || "";
    target.placeholder = "Alexa name";
    target.setAttribute("aria-label", "Alexa name");

    const echo = document.createElement("input");
    echo.type = "text";
    echo.maxLength = 160;
    echo.dataset.field = "echo";
    echo.value = group.echo || "";
    echo.placeholder = "Household default";
    echo.setAttribute("aria-label", "Echo speaker. Leave blank to use the household default.");

    const onPhrases = group.on || { enabled: false, phrases: [], auto: false };
    const offPhrases = group.off || { enabled: false, phrases: [], auto: false };
    const phraseInputs = {};

    function rowCheck(input, text, iconName) {
      const label = document.createElement("label");
      label.className = "cell-check";
      label.title = text;
      const caption = document.createElement("span");
      caption.className = "sr-only";
      caption.textContent = text;
      label.append(input, icon(iconName), caption);
      return label;
    }

    function verbBox(operation, enabled) {
      const box = document.createElement("input");
      box.type = "checkbox";
      box.checked = Boolean(enabled);
      box.dataset.enabled = operation;
      box.setAttribute("aria-label", operation.charAt(0).toUpperCase() + operation.slice(1));
      return box;
    }

    const onBox = verbBox("on", onPhrases.enabled);
    const offBox = verbBox("off", offPhrases.enabled);
    const lockState = group.lock || { enabled: false, phrases: [], auto: false };
    const unlockState = group.unlock || { enabled: false, phrases: [], auto: false };
    const openState = group.open || { enabled: false, phrases: [], auto: false };
    const closeState = group.close || { enabled: false, phrases: [], auto: false };
    const lockBox = verbBox("lock", lockState.enabled);
    const unlockBox = verbBox("unlock", unlockState.enabled);
    const openBox = verbBox("open", openState.enabled);
    const closeBox = verbBox("close", closeState.enabled);

    function rowAction(button, text) {
      const caption = document.createElement("span");
      caption.className = "sr-only";
      caption.textContent = text;
      button.append(caption);
      return button;
    }

    const phrasesButton = document.createElement("button");
    phrasesButton.type = "button";
    phrasesButton.className = "text-button phrases-toggle";
    phrasesButton.append(icon("phrases"));
    phrasesButton.setAttribute("aria-label", "Phrases");
    phrasesButton.setAttribute("aria-expanded", "false");
    phrasesButton.title = "Phrases";
    rowAction(phrasesButton, "Phrases");

    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "text-button remove-button";
    remove.append(icon("trash"));
    remove.setAttribute("aria-label", `Remove ${group.label || "device"}`);
    remove.title = "Delete";
    rowAction(remove, "Delete");

    const drawer = document.createElement("div");
    drawer.className = "phrase-drawer";
    drawer.hidden = true;

    const prefix = document.createElement("input");
    prefix.type = "text";
    prefix.maxLength = 80;
    prefix.required = true;
    prefix.dataset.field = "prefix";
    prefix.value = group.prefix || "";
    prefix.dataset.auto = group.autoPrefix ? "true" : "false";
    prefix.setAttribute("aria-label", "Action ID prefix");
    const prefixWrap = document.createElement("label");
    prefixWrap.className = "prefix-field";
    const prefixHeading = document.createElement("span");
    prefixHeading.className = "field-label";
    prefixHeading.append(icon("hash"), document.createTextNode("Action ID prefix"));
    prefixWrap.append(prefixHeading, prefix);
    drawer.append(prefixWrap);

    phraseInputs.on = appendOperation(drawer, "on", "Turn on", onPhrases, onBox);
    phraseInputs.off = appendOperation(drawer, "off", "Turn off", offPhrases, offBox);
    phraseInputs.lock = appendOperation(drawer, "lock", "Lock", lockState, lockBox);
    phraseInputs.unlock = appendOperation(drawer, "unlock", "Unlock", unlockState, unlockBox);
    phraseInputs.open = appendOperation(drawer, "open", "Open", openState, openBox);
    phraseInputs.close = appendOperation(drawer, "close", "Close", closeState, closeBox);

    const checks = document.createElement("div");
    checks.className = "row-checks";
    checks.append(
      rowCheck(onBox, "On", "power"),
      rowCheck(offBox, "Off", "moon"),
      rowCheck(lockBox, "Lock", "lock"),
      rowCheck(unlockBox, "Unlock", "unlock"),
      rowCheck(openBox, "Open", "door-open"),
      rowCheck(closeBox, "Close", "door"),
      phrasesButton,
      remove,
    );

    card.append(
      name,
      target,
      echo,
      checks,
      drawer,
    );
    deviceRows.append(card);

    phrasesButton.addEventListener("click", () => {
      drawer.hidden = !drawer.hidden;
      phrasesButton.setAttribute("aria-expanded", String(!drawer.hidden));
      if (!drawer.hidden) selectDevice(card);
    });
    remove.addEventListener("click", () => {
      const next = card.nextElementSibling || card.previousElementSibling;
      card.remove();
      if (next && next.classList.contains("device-card")) selectDevice(next);
      updateEmptyState();
      markDirty();
    });

    function fillDefaultPhrases(...verbs) {
      for (const verb of verbs) {
        const input = phraseInputs[verb];
        if (input.dataset.auto !== "false" || input.value.trim() === "") {
          input.value = defaultPhrases(name.value, verb).join("\n");
          input.dataset.auto = "true";
        }
      }
    }

    function syncPhraseSections() {
      for (const verb of builderVerbs) {
        const enabled = card.querySelector(`[data-enabled="${verb}"]`).checked;
        card.querySelector(`[data-phrases="${verb}"]`).closest(".operation").hidden = !enabled;
      }
    }
    for (const box of [onBox, offBox, lockBox, unlockBox, openBox, closeBox]) {
      box.addEventListener("change", () => {
        if (box.checked) fillDefaultPhrases(box.dataset.enabled);
        syncPhraseSections();
        markDirty();
      });
    }
    syncPhraseSections();

    function syncRow() {
      card.dataset.name = name.value.trim();
      card.dataset.target = target.value.trim();
      card.dataset.echo = echo.value.trim();
      remove.setAttribute("aria-label", `Remove ${card.dataset.name || "device"}`);
    }

    function updateActionIds() {
      const base = prefix.value.trim() || slugify(name.value) || "device";
      for (const code of card.querySelectorAll("[data-action-id]")) {
        code.textContent = `${base}_${code.dataset.actionId}`;
      }
      syncRow();
    }

    name.addEventListener("input", () => {
      if (prefix.dataset.auto === "true") prefix.value = slugify(name.value);
      for (const verb of builderVerbs) {
        const input = phraseInputs[verb];
        if (input.dataset.auto === "true") input.value = defaultPhrases(name.value, verb).join("\n");
      }
      updateActionIds();
      markDirty();
    });
    prefix.addEventListener("input", () => {
      prefix.dataset.auto = "false";
      updateActionIds();
      markDirty();
    });
    for (const input of card.querySelectorAll("input, textarea")) {
      if (input === name || input === prefix) continue;
      input.addEventListener("input", () => {
        if (input.matches("textarea")) {
          input.dataset.auto = "false";
        }
        syncRow();
        markDirty();
      });
      input.addEventListener("change", () => {
        syncRow();
        markDirty();
      });
    }
    updateActionIds();
    return card;
  }

  function updateEmptyState() {
    const count = deviceCards().length;
    const empty = count === 0;
    noDevices.hidden = !empty;
    deviceTable.hidden = empty;
    filterWrap.hidden = empty;
    deviceCount.textContent = empty ? "None yet" : count === 1 ? "1 device" : `${count} devices`;
    applyFilter();
  }

  function showBuilder(value) {
    deviceFilter.value = "";
    deviceRows.replaceChildren();
    const parsed = catalogToBuilder(value);
    unmanagedActions = parsed.otherActions;
    let first = null;
    for (const group of parsed.groups) {
      const card = renderGroup(group);
      if (!first) first = card;
    }
    if (first) selectDevice(first);
    updateEmptyState();
  }

  function readGroup(card) {
    const read = (selector) => card.querySelector(selector);
    const phraseList = (operation) => read(`[data-phrases="${operation}"]`).value
      .split(/\r?\n/)
      .map((phrase) => phrase.trim())
      .filter(Boolean);

    return {
      label: read('[data-field="label"]').value.trim(),
      targetName: read('[data-field="target"]').value.trim(),
      prefix: read('[data-field="prefix"]').value.trim(),
      echo: read('[data-field="echo"]').value.trim(),
      on: { enabled: read('[data-enabled="on"]').checked, phrases: phraseList("on") },
      off: { enabled: read('[data-enabled="off"]').checked, phrases: phraseList("off") },
      lock: { enabled: read('[data-enabled="lock"]').checked, phrases: phraseList("lock") },
      unlock: { enabled: read('[data-enabled="unlock"]').checked, phrases: phraseList("unlock") },
      open: { enabled: read('[data-enabled="open"]').checked, phrases: phraseList("open") },
      close: { enabled: read('[data-enabled="close"]').checked, phrases: phraseList("close") },
    };
  }

  function buildCatalog() {
    const actions = Object.assign(Object.create(null), clone(unmanagedActions));
    const prefixes = new Set();
    for (const card of deviceCards()) {
      const group = readGroup(card);
      if (!group.label) throw new Error("Enter a friendly name for each device or group.");
      if (!group.targetName) throw new Error(`Enter the Alexa-recognized name for ${group.label}.`);
      if (/^turn\s+(on|off)\b/i.test(group.targetName)) {
        throw new Error(`Enter only the home device or group name for ${group.label}, not an on/off command.`);
      }
      const prefix = group.prefix || slugify(group.label);
      if (!/^[a-z0-9_]+$/.test(prefix)) {
        throw new Error(`The action ID prefix for ${group.label} must use lowercase letters, numbers, and underscores.`);
      }
      if (prefixes.has(prefix)) throw new Error(`Action ID prefix "${prefix}" is used more than once.`);
      prefixes.add(prefix);

      for (const operation of builderVerbs) {
        const actionId = `${prefix}_${operation}`;
        if (Object.prototype.hasOwnProperty.call(actions, actionId)) {
          throw new Error(`Action ID "${actionId}" is already used by another action.`);
        }
        const action = group[operation];
        const physical = physicalVerbs.includes(operation);
        if (!action.enabled && action.phrases.length === 0) continue;
        if (action.enabled && action.phrases.length === 0) {
          throw new Error(`Add at least one spoken phrase for the ${operation} action on ${group.label}.`);
        }
        const entry = {
          description: physical
            ? `${operation.charAt(0).toUpperCase()}${operation.slice(1)} ${group.label}`
            : `Turn ${group.label} ${operation}`,
          phrases: action.phrases,
          adapter: "alexa",
          target: physical ? `${operation} ${group.targetName}` : `turn ${operation} ${group.targetName}`,
          operation: "command",
          risk: physical ? "high" : "low",
          confirmationRequired: physical,
          enabled: action.enabled,
        };
        if (group.echo) entry.device = group.echo;
        actions[actionId] = entry;
      }
    }
    return { version: 1, actions };
  }

  function parseCatalog(raw) {
    const value = JSON.parse(raw);
    if (!value || value.version !== 1 || !value.actions || Array.isArray(value.actions) || typeof value.actions !== "object") {
      throw new Error("Catalog must be version 1 and contain an actions object.");
    }
    return value;
  }

  function showMode() {
    settingsPanel.hidden = mode !== "settings";
    editor.hidden = mode === "settings";
    builderPanel.hidden = mode !== "builder";
    jsonPanel.hidden = mode !== "json";
    builderTab.setAttribute("aria-selected", String(mode === "builder"));
    jsonTab.setAttribute("aria-selected", String(mode === "json"));
    settingsTab.setAttribute("aria-selected", String(mode === "settings"));
  }

  function setMode(nextMode) {
    if (nextMode === mode) return;
    try {
      if (mode !== "json" && nextMode === "json") {
        catalogInput.value = `${JSON.stringify(buildCatalog(), null, 2)}\n`;
      } else if (mode === "json") {
        catalog = parseCatalog(catalogInput.value);
        showBuilder(catalog);
      }
      mode = nextMode;
      showMode();
    } catch (error) {
      setStatus(error.message, "alert");
    }
  }

  async function loadCatalog(successMessage) {
    setStatus("Loading action catalog…");
    const response = await fetch("/v1/admin/actions", {
      cache: "no-store",
    });
    if (!response.ok) throw new Error(await responseError(response));
    catalog = parseCatalog(JSON.stringify(await response.json()));
    showBuilder(catalog);
    catalogInput.value = `${JSON.stringify(catalog, null, 2)}\n`;
    if (mode !== "settings") mode = "builder";
    showMode();
    dirty = false;
    setStatus(successMessage || "Actions loaded. Changes are not applied until saved.");
  }

  async function saveCatalog() {
    setStatus("Validating and saving…");
    const value = mode === "builder" ? buildCatalog() : parseCatalog(catalogInput.value);
    const response = await fetch("/v1/admin/actions", {
      method: "PUT",
      headers: headers(),
      body: JSON.stringify(value),
    });
    if (!response.ok) throw new Error(await responseError(response));
    const result = await response.json();
    await loadCatalog(`Saved ${result.actions} configured actions. Android clients will load them on refresh.`);
  }

  function downloadCatalog() {
    const value = mode === "builder" ? buildCatalog() : parseCatalog(catalogInput.value);
    const blob = new Blob([`${JSON.stringify(value, null, 2)}\n`], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "actions.json";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }

  builderTab.addEventListener("click", () => setMode("builder"));
  jsonTab.addEventListener("click", () => setMode("json"));
  settingsTab.addEventListener("click", () => setMode("settings"));
  deviceRows.addEventListener("keydown", (event) => {
    if (event.target.closest("input, textarea, select, button")) return;
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
    const items = [...deviceRows.children].filter((row) => !row.hidden);
    if (items.length === 0) return;
    event.preventDefault();
    const index = items.indexOf(document.activeElement);
    let next = index;
    if (event.key === "ArrowDown") next = index < 0 ? 0 : Math.min(items.length - 1, index + 1);
    if (event.key === "ArrowUp") next = index < 0 ? 0 : Math.max(0, index - 1);
    if (event.key === "Home") next = 0;
    if (event.key === "End") next = items.length - 1;
    const row = items[next];
    if (row && row.classList.contains("device-card")) selectDevice(row, { focusRow: true });
  });
  deviceFilter.addEventListener("input", applyFilter);
  deviceFilter.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && deviceFilter.value) {
      deviceFilter.value = "";
      applyFilter();
      event.preventDefault();
    } else if (event.key === "ArrowDown") {
      const first = [...deviceRows.children].find((row) => !row.hidden);
      if (!first) return;
      event.preventDefault();
      first.focus();
    }
  });
  document.getElementById("add-device").addEventListener("click", () => {
    deviceFilter.value = "";
    renderGroup({
      label: "",
      prefix: "",
      targetName: "",
      echo: "",
      on: { enabled: true, phrases: [], auto: true },
      off: { enabled: true, phrases: [], auto: true },
      autoPrefix: true,
    });
    const created = deviceRows.lastElementChild;
    selectDevice(created, { revealEditor: true });
    updateEmptyState();
    markDirty();
    created.querySelector('[data-field="label"]').focus();
  });
  document.getElementById("refresh").addEventListener("click", async () => {
    if (dirty && !window.confirm("Discard your unsaved changes and reload the catalog?")) return;
    try {
      await loadCatalog();
    } catch (error) {
      setStatus(error.message, "alert");
    }
  });
  document.getElementById("save").addEventListener("click", async () => {
    try {
      await saveCatalog();
    } catch (error) {
      setStatus(error.message, "alert");
    }
  });
  document.getElementById("import").addEventListener("click", () => fileInput.click());
  fileInput.addEventListener("change", async () => {
    const file = fileInput.files?.[0];
    if (!file) return;
    if (file.size > 1_048_576) {
      setStatus("Import file is too large (maximum 1 MiB).", "alert");
      fileInput.value = "";
      return;
    }
    try {
      catalogInput.value = await file.text();
      mode = "json";
      builderPanel.hidden = true;
      jsonPanel.hidden = false;
      builderTab.setAttribute("aria-selected", "false");
      jsonTab.setAttribute("aria-selected", "true");
      dirty = true;
      setStatus("Imported into the advanced editor; validate and save to apply it.");
    } catch {
      setStatus("Could not read the selected JSON file.", "alert");
    }
    fileInput.value = "";
  });
  document.getElementById("export").addEventListener("click", () => {
    try {
      downloadCatalog();
      setStatus("Exported the current action catalog.");
    } catch (error) {
      setStatus(error.message, "alert");
    }
  });
  catalogInput.addEventListener("input", markDirty);
  loadCatalog().catch(error => setStatus(error.message, "alert"));
})();

(() => {
  const status = document.getElementById("release-status");
  const choice = document.getElementById("release-choice");
  const releaseSelect = document.getElementById("release-select");
  const installButton = document.getElementById("install-release");
  const installLatest = document.getElementById("install-latest");
  const showOther = document.getElementById("show-other-builds");
  const updateBanner = document.getElementById("update-banner");
  const updateBannerText = document.getElementById("update-banner-text");
  const updateBannerInstall = document.getElementById("update-banner-install");
  const updateBannerSettings = document.getElementById("update-banner-settings");
  const settingsTab = document.getElementById("settings-tab");
  const autoUpdate = document.getElementById("auto-update");
  const autoUpdateStatus = document.getElementById("auto-update-status");
  const installModal = document.getElementById("install-modal");
  const installCard = document.getElementById("install-card");
  const installTitle = document.getElementById("install-modal-title");
  const installComment = document.getElementById("install-modal-comment");
  const asides = [
    "Teaching the new build which lights are the porch lights.",
    "The Echo is clearing its throat.",
    "Asking the porch lights to look surprised.",
    "The glasses are holding still. Mostly.",
    "Packing the old build a small lunch.",
    "Docker is taking the scenic route.",
    "Promising the locks we will still ask first.",
    "The possum is supervising. Loosely.",
    "Whispering the version number down the tunnel.",
    "The server is putting on its good sweater.",
    "Counting the lights so none of them feel left out.",
    "Telling Alexa this one is a surprise.",
    "Folding the previous build into a neat square.",
    "The new build is finding the light switches.",
    "Shushing the other containers.",
    "Moving the house one careful inch.",
  ];
  let polling = false;
  let busy = false;
  let otherOpen = false;
  let commentTimer = 0;
  let lastAside = -1;

  function installHeading(version, label) {
    const named = buildNumber(String(label).trim()) ? String(label).trim() : "";
    const numbered = buildNumber(version) ? String(version) : "";
    const build = named || numbered;
    return build ? `Installing build ${build}` : "Installing the new build";
  }

  function nextAside() {
    let index = Math.floor(Math.random() * asides.length);
    if (asides.length > 1 && index === lastAside) index = (index + 1) % asides.length;
    lastAside = index;
    installComment.textContent = asides[index];
  }

  function showInstall(version, label) {
    installTitle.textContent = installHeading(version, label);
    const alreadyOpen = !installModal.hidden;
    installModal.hidden = false;
    document.body.classList.add("installing");
    const page = document.querySelector("main");
    if (page) page.inert = true;
    if (alreadyOpen) return;
    nextAside();
    window.clearInterval(commentTimer);
    commentTimer = window.setInterval(nextAside, 4200);
    installCard.focus();
  }

  function hideInstall() {
    window.clearInterval(commentTimer);
    commentTimer = 0;
    installModal.hidden = true;
    document.body.classList.remove("installing");
    const page = document.querySelector("main");
    if (page) page.inert = false;
  }

  function setButtonLabel(button, text) {
    const label = button.querySelector(".btn-label");
    if (label) label.textContent = text;
    else button.textContent = text;
  }

  function setReleaseControls(disabled) {
    installLatest.disabled = disabled;
    updateBannerInstall.disabled = disabled;
    updateBannerSettings.disabled = disabled;
    showOther.disabled = disabled;
    releaseSelect.disabled = disabled;
    installButton.disabled = disabled;
  }

  function setUpdateBanner(available, latest = "", installing = false, auto = false) {
    const show = Boolean(available || installing);
    updateBanner.hidden = !show;
    if (available) settingsTab.dataset.update = "true";
    else delete settingsTab.dataset.update;
    if (installing) {
      updateBannerText.textContent = latest
        ? `Installing server build ${latest}.`
        : "Installing the new server build.";
      updateBannerInstall.hidden = true;
    } else if (available && auto) {
      updateBannerText.textContent = `Server build ${latest} will install automatically.`;
      updateBannerInstall.hidden = false;
      updateBannerInstall.dataset.version = latest;
      setButtonLabel(updateBannerInstall, `Update to ${latest}`);
    } else if (available) {
      updateBannerText.textContent = `Server build ${latest} is ready to install.`;
      updateBannerInstall.hidden = false;
      updateBannerInstall.dataset.version = latest;
      setButtonLabel(updateBannerInstall, `Update to ${latest}`);
    } else {
      delete updateBannerInstall.dataset.version;
    }
  }

  function setRelease(message, tone = "") {
    status.textContent = message;
    if (tone) status.dataset.tone = tone;
    else delete status.dataset.tone;
  }

  async function responseError(response) {
    try {
      const body = await response.json();
      return body.error?.message || `Request failed (${response.status}).`;
    } catch {
      return `Request failed (${response.status}).`;
    }
  }

  function formatCreated(value) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "";
    return date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
  }

  function buildRecord(build) {
    if (typeof build === "string" || typeof build === "number") {
      return { version: String(build), created: "" };
    }
    return {
      version: String(build?.version || ""),
      created: String(build?.created || ""),
    };
  }

  function buildVersion(build) {
    return buildRecord(build).version;
  }

  function buildText(build, current) {
    const record = buildRecord(build);
    const created = formatCreated(record.created);
    const running = record.version === current ? " (running)" : "";
    return created ? `Build ${record.version} — ${created}${running}` : `Build ${record.version}${running}`;
  }

  function runningBuild() {
    const match = (document.getElementById("running-build")?.textContent || "").match(/(\d+)\s*$/);
    return match ? match[1] : "";
  }

  function buildNumber(version) {
    if (!/^[1-9]\d{0,11}$/.test(String(version))) return null;
    const value = Number(version);
    return Number.isSafeInteger(value) ? value : null;
  }

  function newerThan(latest, current) {
    const next = buildNumber(latest);
    const running = buildNumber(current);
    return next !== null && running !== null && next > running;
  }

  function olderThan(version, current) {
    const candidate = buildNumber(version);
    const running = buildNumber(current);
    return candidate !== null && running !== null && candidate < running;
  }

  function setAutoUpdateStatus(message, tone = "") {
    if (!autoUpdateStatus) return;
    autoUpdateStatus.textContent = message;
    if (tone) autoUpdateStatus.dataset.tone = tone;
    else delete autoUpdateStatus.dataset.tone;
  }

  function renderAutoUpdate(body) {
    if (!autoUpdate) return;
    autoUpdate.checked = body.autoUpdate === true;
    if (!body.enabled) {
      setAutoUpdateStatus("Automatic updates stay saved here. They start after remote install is set up on this host.");
      return;
    }
    if (body.autoUpdate === true) {
      setAutoUpdateStatus("Newer published builds install automatically. Meta Home and alexaproxy restart together.");
      return;
    }
    setAutoUpdateStatus("Automatic updates stay off until you turn them on.");
  }

  function render(body) {
    const previous = releaseSelect.value;
    releaseSelect.replaceChildren();
    installLatest.hidden = true;
    installLatest.parentElement.hidden = true;
    showOther.hidden = true;
    renderAutoUpdate(body);
    if (!body.enabled) {
      choice.hidden = true;
      otherOpen = false;
      setUpdateBanner(false);
      setRelease("Remote install is not set up on this host yet.");
      return;
    }
    const current = String(body.currentVersion || runningBuild());
    const latest = String(body.latest || "");
    const job = body.job || {};
    const installing = job.status === "installing";
    const updateAvailable = !installing && newerThan(latest, current);
    setUpdateBanner(updateAvailable, installing ? String(job.version || latest) : latest, installing, body.autoUpdate === true);
    if (installing) {
      setRelease(job.message || `Installing build ${job.version}. This page will reload when it is ready.`);
    } else if (job.status === "failed") {
      setRelease(job.message || "Install failed.", "alert");
    } else if (updateAvailable) {
      setRelease(`Newest published build is ${latest}.`);
    } else if (latest && latest === current) {
      setRelease("No newer build is available.");
    } else if (latest) {
      setRelease(`Newest published build is ${latest}.`);
    } else {
      setRelease("No published builds were found.");
    }
    installLatest.hidden = !updateAvailable;
    installLatest.parentElement.hidden = !updateAvailable;
    if (updateAvailable) {
      installLatest.dataset.version = latest;
      setButtonLabel(installLatest, `Update to latest (${latest})`);
    } else {
      delete installLatest.dataset.version;
    }
    for (const build of body.builds || []) {
      const version = buildVersion(build);
      if (!olderThan(version, current)) continue;
      const option = document.createElement("option");
      option.value = version;
      option.textContent = buildText(build, current);
      releaseSelect.append(option);
    }
    const hasOlder = releaseSelect.options.length > 0;
    if (!hasOlder) otherOpen = false;
    showOther.hidden = !hasOlder;
    setButtonLabel(showOther, otherOpen ? "Hide previous builds" : "Show previous builds");
    choice.hidden = !otherOpen || !hasOlder;
    showOther.setAttribute("aria-expanded", String(!choice.hidden));
    if (previous && Array.from(releaseSelect.options).some((option) => option.value === previous)) {
      releaseSelect.value = previous;
    }
    setReleaseControls(busy || installing);
    if (installing) {
      const jobVersion = String(job.version || "");
      showInstall(jobVersion, jobVersion);
      poll(jobVersion);
    } else if (!busy) {
      hideInstall();
    }
  }

  async function install(version, label) {
    if (busy) return;
    const prompt = version === "latest"
      ? `Update to build ${label}? Meta Home will restart, then this page will reload.`
      : `Install ${label}? This replaces the running build. Meta Home will restart, then this page will reload.`;
    if (!window.confirm(prompt)) return;
    busy = true;
    setReleaseControls(true);
    setUpdateBanner(false, label, true);
    showInstall(version, label);
    setRelease(`Installing build ${label}. This page will reload when it is ready.`);
    try {
      const response = await fetch("/v1/admin/releases", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ version }),
      });
      const body = await response.json().catch(() => ({}));
      if (response.status === 200 && body.status === "already") {
        busy = false;
        hideInstall();
        setRelease(body.message || `Build ${label} is already running.`);
        await load();
        return;
      }
      if (!response.ok) {
        busy = false;
        hideInstall();
        setRelease(body.error?.message || `Request failed (${response.status}).`, "alert");
        await load();
        return;
      }
      const installed = String(body.version || label);
      showInstall(installed, installed);
      setRelease(`Installing build ${installed}. This page will reload when it is ready.`);
      poll(installed);
    } catch (error) {
      busy = false;
      hideInstall();
      setRelease(error.message || "Remote update is unavailable.", "alert");
    }
  }

  function poll(target) {
    if (polling) return;
    polling = true;
    const started = Date.now();
    const waiting = `Installing build ${target}. This page will reload when it is ready.`;
    let sawTarget = false;
    const tick = async () => {
      try {
        const response = await fetch("/v1/admin/releases", { cache: "no-store" });
        if (!response.ok) throw new Error(await responseError(response));
        const body = await response.json();
        const job = body.job || {};
        if (job.status === "failed") {
          polling = false;
          busy = false;
          render(body);
          setRelease(job.message || "Install failed. The previous build is still running.", "alert");
          return;
        }
        if (String(body.currentVersion || "") === target) {
          if (!sawTarget) {
            sawTarget = true;
            setRelease(`Build ${target} is ready. Finishing the updater…`);
            window.setTimeout(tick, 2000);
            return;
          }
          polling = false;
          setRelease(`Build ${target} is ready. Reloading…`);
          window.location.reload();
          return;
        }
        sawTarget = false;
        if (job.status !== "installing") {
          polling = false;
          busy = false;
          render(body);
          setRelease("Install did not finish. The running build is shown above.", "alert");
          return;
        }
        setRelease(waiting);
      } catch {
        if (Date.now() - started > 180000) {
          polling = false;
          busy = false;
          hideInstall();
          setRelease("The server is still restarting. Reload this page in a moment.", "alert");
          return;
        }
        setRelease(waiting);
      }
      window.setTimeout(tick, 2000);
    };
    window.setTimeout(tick, 3000);
  }

  async function load() {
    const response = await fetch("/v1/admin/releases");
    if (!response.ok) throw new Error(await responseError(response));
    render(await response.json());
  }

  installLatest.addEventListener("click", () => {
    const version = installLatest.dataset.version;
    if (!version) return;
    install("latest", version);
  });
  updateBannerInstall.addEventListener("click", () => {
    const version = updateBannerInstall.dataset.version || installLatest.dataset.version;
    if (!version) return;
    install("latest", version);
  });
  updateBannerSettings.addEventListener("click", () => {
    settingsTab.click();
  });
  showOther.addEventListener("click", () => {
    otherOpen = choice.hidden && releaseSelect.options.length > 0;
    choice.hidden = !otherOpen;
    setButtonLabel(showOther, otherOpen ? "Hide previous builds" : "Show previous builds");
    showOther.setAttribute("aria-expanded", String(otherOpen));
  });
  installButton.addEventListener("click", () => {
    const version = releaseSelect.value;
    const option = releaseSelect.selectedOptions[0];
    if (!version || !option) return;
    install(version, option.textContent);
  });
  document.getElementById("refresh-releases").addEventListener("click", () => {
    setRelease("Checking for a newer build…");
    load().catch(error => setRelease(error.message, "alert"));
  });
  if (autoUpdate) {
    autoUpdate.addEventListener("change", async () => {
      const enabled = autoUpdate.checked;
      autoUpdate.disabled = true;
      setAutoUpdateStatus(enabled ? "Turning automatic updates on…" : "Turning automatic updates off…");
      try {
        const response = await fetch("/v1/admin/settings", {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ autoUpdate: enabled }),
        });
        if (!response.ok) throw new Error(await responseError(response));
        const body = await response.json();
        autoUpdate.checked = body.autoUpdate === true;
        try {
          await load();
        } catch (error) {
          setAutoUpdateStatus(error.message || "Automatic updates were saved. Reload this page to refresh the build list.", "alert");
        }
      } catch (error) {
        autoUpdate.checked = !enabled;
        setAutoUpdateStatus(error.message || "Automatic updates could not be saved.", "alert");
      } finally {
        autoUpdate.disabled = false;
      }
    });
  }
  setRelease("Checking for a newer build…");
  load().catch(error => setRelease(error.message, "alert"));
})();

(() => {
  const select = document.getElementById("default-echo-select");
  const saveButton = document.getElementById("save-default-echo");
  const refreshButton = document.getElementById("refresh-default-echo");
  const status = document.getElementById("default-echo-status");
  const summary = document.getElementById("default-echo-toggle");
  const editor = document.getElementById("default-echo-editor");
  const valueEl = document.getElementById("default-echo-value");
  const changeEl = document.getElementById("default-echo-change");
  const idPattern = /^[a-f0-9]{64}$/;
  let savedId = "";
  let savedLabel = "None";
  let saving = false;

  function setOpen(open) {
    if (!open && select.value !== savedId) select.value = savedId;
    editor.hidden = !open;
    summary.setAttribute("aria-expanded", String(open));
    changeEl.textContent = open ? "Close" : "Change";
  }

  function setSummary(label, tone = "") {
    valueEl.textContent = label;
    if (tone) summary.dataset.tone = tone;
    else delete summary.dataset.tone;
  }

  function setDefaultStatus(message, tone = "") {
    status.textContent = message;
    if (tone) status.dataset.tone = tone;
    else delete status.dataset.tone;
  }

  async function responseError(response) {
    try {
      const body = await response.json();
      return body.error?.message || `Request failed (${response.status}).`;
    } catch {
      return `Request failed (${response.status}).`;
    }
  }

  function optionLabel(device) {
    const name = String(device?.name || "Echo");
    return device?.online ? name : `${name} (offline)`;
  }

  function fillSelect(devices, defaultDeviceId) {
    select.replaceChildren();
    const none = document.createElement("option");
    none.value = "";
    none.textContent = "No household default";
    select.append(none);
    const seen = new Set();
    for (const device of devices) {
      const id = String(device?.id || "");
      if (!idPattern.test(id) || seen.has(id)) continue;
      seen.add(id);
      const option = document.createElement("option");
      option.value = id;
      option.textContent = optionLabel(device);
      select.append(option);
    }
    if (defaultDeviceId && idPattern.test(defaultDeviceId) && !seen.has(defaultDeviceId)) {
      const missing = document.createElement("option");
      missing.value = defaultDeviceId;
      missing.textContent = "Saved Echo is not in the current list";
      select.append(missing);
    }
    select.value = defaultDeviceId && idPattern.test(defaultDeviceId) ? defaultDeviceId : "";
  }

  function savedChoice() {
    const selected = select.selectedOptions[0];
    if (!selected || selected.value === "") return "None";
    return selected.textContent;
  }

  async function loadDefaultEcho(options = {}) {
    if (!options.quiet) setDefaultStatus("Loading Echo speakers…");
    saveButton.disabled = true;
    refreshButton.disabled = true;
    try {
      const response = await fetch("/v1/admin/settings", { cache: "no-store" });
      if (!response.ok) throw new Error(await responseError(response));
      const body = await response.json();
      const devices = Array.isArray(body.devices) ? body.devices : [];
      fillSelect(devices, String(body.defaultDeviceId || ""));
      savedId = select.value;
      savedLabel = devices.length === 0 ? "No Echo speakers" : savedChoice();
      setSummary(savedLabel);
      if (devices.length === 0) {
        setDefaultStatus("No Echo speakers are available yet.");
      } else if (body.defaultDeviceId) {
        setDefaultStatus("Android uses this Echo unless a phone has chosen another one.");
      } else {
        setDefaultStatus("Choose the Echo the Android app should use by default.");
      }
    } finally {
      saveButton.disabled = false;
      refreshButton.disabled = false;
    }
  }

  async function saveDefaultEcho() {
    setDefaultStatus("Saving…");
    saving = true;
    saveButton.disabled = true;
    refreshButton.disabled = true;
    try {
      const response = await fetch("/v1/admin/settings", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ defaultDeviceId: select.value }),
      });
      if (!response.ok) throw new Error(await responseError(response));
      await loadDefaultEcho({ quiet: true });
      setOpen(false);
    } catch (error) {
      setDefaultStatus(error.message, "alert");
      saveButton.disabled = false;
      refreshButton.disabled = false;
    } finally {
      saving = false;
    }
  }

  summary.addEventListener("click", () => {
    if (saving) return;
    setOpen(editor.hidden);
  });
  refreshButton.addEventListener("click", () => {
    loadDefaultEcho().catch((error) => {
      setSummary(error.message, "alert");
      setDefaultStatus(error.message, "alert");
    });
  });
  saveButton.addEventListener("click", () => {
    saveDefaultEcho();
  });
  loadDefaultEcho({ quiet: true }).catch((error) => {
    setSummary(error.message, "alert");
    setDefaultStatus(error.message, "alert");
  });
})();

(() => {
  const input = document.getElementById("unlock-voice-code");
  const saveButton = document.getElementById("save-unlock-code");
  const clearButton = document.getElementById("clear-unlock-code");
  const state = document.getElementById("unlock-code-state");
  const status = document.getElementById("unlock-code-status");
  if (!input || !saveButton || !clearButton || !state || !status) return;
  const codePattern = /^[0-9]{4}$/;
  const savedMask = "****";
  let codeSaved = false;

  function setStatus(message, tone = "") {
    status.textContent = message;
    if (tone) status.dataset.tone = tone;
    else delete status.dataset.tone;
  }

  function showingSavedMask() {
    return input.dataset.saved === "true" && input.value === savedMask;
  }

  function showSavedMask() {
    input.dataset.saved = "true";
    input.type = "text";
    input.value = savedMask;
    input.setAttribute("aria-label", "Four-digit code saved");
  }

  function clearSavedMask() {
    delete input.dataset.saved;
    input.type = "password";
    input.removeAttribute("aria-label");
    if (input.value === savedMask) input.value = "";
  }

  function enteredCode() {
    if (showingSavedMask()) return "";
    return input.value.trim();
  }

  function restoreIdleField() {
    if (codeSaved) showSavedMask();
    else {
      clearSavedMask();
      input.value = "";
    }
  }

  function setState(saved) {
    codeSaved = saved === true;
    state.textContent = codeSaved
      ? "A code is saved on the server. The phone never receives it."
      : "No unlock voice code is saved. Unlock stays blocked until one is saved.";
    restoreIdleField();
  }

  async function responseError(response) {
    try {
      const body = await response.json();
      return body.error?.message || `Request failed (${response.status}).`;
    } catch {
      return `Request failed (${response.status}).`;
    }
  }

  async function loadUnlockCode() {
    const response = await fetch("/v1/admin/settings", { cache: "no-store" });
    if (!response.ok) throw new Error(await responseError(response));
    const body = await response.json();
    setState(body.unlockVoiceCodeSet === true);
  }

  async function saveUnlockCode(code) {
    saveButton.disabled = true;
    clearButton.disabled = true;
    setStatus(code === "" ? "Clearing…" : "Saving…");
    try {
      const response = await fetch("/v1/admin/settings", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ unlockVoiceCode: code }),
      });
      if (!response.ok) throw new Error(await responseError(response));
      const body = await response.json();
      setState(body.unlockVoiceCodeSet === true);
      setStatus(code === "" ? "Code cleared." : "Code saved.");
    } catch (error) {
      setStatus(error.message, "alert");
    } finally {
      saveButton.disabled = false;
      clearButton.disabled = false;
    }
  }

  input.addEventListener("focus", () => {
    if (showingSavedMask()) {
      clearSavedMask();
      input.value = "";
    }
  });
  input.addEventListener("blur", () => {
    if (input.value.trim() === "" && codeSaved) showSavedMask();
  });
  input.addEventListener("keydown", (event) => {
    if (event.key !== "Enter") return;
    event.preventDefault();
    saveButton.click();
  });
  saveButton.addEventListener("click", () => {
    const code = enteredCode();
    if (!codePattern.test(code)) {
      setStatus("Enter the four-digit Alexa voice code.", "alert");
      return;
    }
    saveUnlockCode(code);
  });
  clearButton.addEventListener("click", () => {
    saveUnlockCode("");
  });
  loadUnlockCode().catch((error) => {
    state.textContent = error.message;
    state.dataset.tone = "alert";
  });
})();

(() => {
  const list = document.getElementById("diagnostics-list");
  const tableWrap = document.getElementById("diagnostics-table-wrap");
  const table = document.getElementById("diagnostics-table");
  const status = document.getElementById("diagnostics-status");
  const emptyFilter = document.getElementById("diagnostics-filter-empty");
  const refreshButton = document.getElementById("refresh-diagnostics");
  const copyButton = document.getElementById("copy-diagnostics");
  const toast = document.getElementById("admin-toast");
  const toastText = document.getElementById("admin-toast-text");
  const clearButton = document.getElementById("clear-diagnostics-filters");
  const filterInput = document.getElementById("diagnostics-filter");
  const fromInput = document.getElementById("diagnostics-from");
  const toInput = document.getElementById("diagnostics-to");
  const activeFilters = document.getElementById("diagnostics-active-filters");
  const presetGroup = document.getElementById("diagnostics-presets");
  const settingsTab = document.getElementById("settings-tab");
  const columnFilters = [
    createColumnFilter("call", "Call", (event) => event.call || "provider", false),
    createColumnFilter("action", "Action", (event) => event.actionId || "", true),
    createColumnFilter("client", "Client ID", (event) => event.clientId || "", true),
    createColumnFilter("http", "HTTP", (event) => event.status ? String(event.status) : "", true),
    createColumnFilter("outcome", "Outcome", (event) => event.outcome || "", true),
    createColumnFilter("error", "Provider error", (event) => event.providerError || "", true),
  ];
  if (!list || !tableWrap || !table || !status || !emptyFilter || !refreshButton || !copyButton || !clearButton || !filterInput || !fromInput || !toInput || !activeFilters || !presetGroup || !toast || !toastText || columnFilters.some((filter) => !filter)) return;
  let toastTimer = 0;

  const sortButtons = [...table.querySelectorAll("th button[data-sort]")];
  const presetButtons = [...presetGroup.querySelectorAll("button[data-range]")];
  let latestEvents = [];
  let visibleEvents = [];
  let sortKey = "at";
  let sortDir = "desc";
  let activePreset = "";

  function setStatus(message, tone) {
    status.textContent = message;
    if (tone) status.dataset.tone = tone;
    else delete status.dataset.tone;
  }

  function showToast(message, tone) {
    toastText.textContent = message;
    if (tone) toast.dataset.tone = tone;
    else delete toast.dataset.tone;
    toast.hidden = false;
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => {
      toast.hidden = true;
    }, 2800);
  }

  function eventValue(event, key) {
    if (key === "status") return Number(event.status) || 0;
    if (key === "call") return event.call || "provider";
    return event[key] == null ? "" : String(event[key]);
  }

  function formatTime(value) {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      second: "2-digit",
    });
  }

  function eventLine(event) {
    const parts = [
      event.at || "",
      event.call || "provider",
      event.actionId || "",
      event.clientId || "",
      event.status ? `HTTP ${event.status}` : "",
      event.outcome || "",
    ].filter(Boolean);
    const line = parts.join(" · ");
    return event.providerError ? `${line}\n${event.providerError}` : line;
  }

  function diagnosticsText(events) {
    if (!Array.isArray(events) || events.length === 0) {
      return "No provider calls recorded yet.";
    }
    return [`${events.length} recent provider call${events.length === 1 ? "" : "s"}.`, ...events.map(eventLine)].join("\n\n");
  }

  function matchesQuery(value, query, anchored = true) {
    if (!query) return true;
    const text = String(value || "").toLowerCase();
    const pattern = query.toLowerCase();
    if (!pattern.includes("*") && !pattern.includes("?")) {
      return text.includes(pattern);
    }
    const escaped = pattern.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, ".");
    return new RegExp(anchored ? `^${escaped}$` : escaped).test(text);
  }

  function rangeBound(input) {
    if (!input.value) return null;
    const date = new Date(input.value);
    return Number.isNaN(date.getTime()) ? null : date.getTime();
  }

  function pad(value) {
    return String(value).padStart(2, "0");
  }

  function toLocalInput(date) {
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
  }

  function startOfDay(date) {
    return new Date(date.getFullYear(), date.getMonth(), date.getDate());
  }

  function applyPreset(name) {
    const now = new Date();
    let from = now;
    let to = now;
    if (name === "30m") from = new Date(now.getTime() - 30 * 60 * 1000);
    else if (name === "1h") from = new Date(now.getTime() - 60 * 60 * 1000);
    else if (name === "today") from = startOfDay(now);
    else if (name === "yesterday") {
      from = startOfDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1));
      to = new Date(from.getFullYear(), from.getMonth(), from.getDate(), 23, 59, 59);
    } else if (name === "week") {
      from = startOfDay(now);
      from.setDate(from.getDate() - from.getDay());
    } else {
      return;
    }
    activePreset = name;
    fromInput.value = toLocalInput(from);
    toInput.value = toLocalInput(to);
    updatePresetButtons();
    renderTable();
  }

  function updatePresetButtons() {
    for (const button of presetButtons) {
      button.setAttribute("aria-pressed", String(button.dataset.range === activePreset));
    }
  }

  function optionLabel(value) {
    return value ? value : "(blank)";
  }

  function createColumnFilter(key, label, getValue, allowBlank) {
    const root = document.querySelector(`.diag-filter[data-column="${key}"]`);
    const input = document.getElementById(`diagnostics-${key}`);
    const menu = document.getElementById(`diagnostics-${key}-menu`);
    const chips = document.getElementById(`diagnostics-${key}-chips`);
    const options = menu ? menu.querySelector(".diag-filter-options") : null;
    const clearBtn = root ? root.querySelector(".diag-filter-clear") : null;
    const openBtn = root ? root.querySelector(".diag-filter-open") : null;
    if (!root || !input || !menu || !chips || !options || !clearBtn || !openBtn) return null;
    return {
      key,
      label,
      getValue,
      allowBlank,
      root,
      input,
      menu,
      chips,
      options,
      clearBtn,
      openBtn,
      selected: new Set(),
      values: [],
      highlight: -1,
    };
  }

  function matchesColumnFilter(filter, event) {
    const value = filter.getValue(event);
    if (filter.selected.size > 0) return filter.selected.has(value);
    return matchesQuery(value, filter.input.value.trim().toLowerCase());
  }

  function filterIsActive(filter) {
    return filter.selected.size > 0 || Boolean(filter.input.value.trim());
  }

  function matchesFilters(event) {
    const query = filterInput.value.trim().toLowerCase();
    const from = rangeBound(fromInput);
    const to = rangeBound(toInput);
    const at = event.at ? new Date(event.at).getTime() : NaN;
    if (from != null && (Number.isNaN(at) || at < from)) return false;
    if (to != null && (Number.isNaN(at) || at > to)) return false;
    if (columnFilters.some((filter) => !matchesColumnFilter(filter, event))) return false;
    if (!query) return true;
    const haystack = [
      event.at,
      formatTime(event.at),
      event.call || "provider",
      event.actionId,
      event.clientId,
      event.status ? String(event.status) : "",
      event.status ? `HTTP ${event.status}` : "",
      event.outcome,
      event.providerError,
    ].filter(Boolean).join(" ");
    return matchesQuery(haystack, query, false);
  }

  function compareEvents(left, right) {
    const a = eventValue(left, sortKey);
    const b = eventValue(right, sortKey);
    let order = 0;
    if (typeof a === "number" && typeof b === "number") order = a - b;
    else order = String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: "base" });
    if (order === 0) order = String(left.at || "").localeCompare(String(right.at || ""));
    return sortDir === "asc" ? order : -order;
  }

  function updateSortHeaders() {
    for (const button of sortButtons) {
      const header = button.closest("th");
      if (!header) continue;
      if (button.dataset.sort === sortKey) {
        header.setAttribute("aria-sort", sortDir === "asc" ? "ascending" : "descending");
      } else {
        header.setAttribute("aria-sort", "none");
      }
    }
  }

  function uniqueValues(values, allowBlank) {
    const unique = new Set(values.filter((value) => allowBlank || Boolean(value)));
    return [...unique].sort((left, right) => optionLabel(left).localeCompare(optionLabel(right), undefined, { numeric: true }));
  }

  function visibleFilterValues(filter) {
    const query = filter.input.value.trim().toLowerCase();
    const values = uniqueValues([...filter.values, ...filter.selected], filter.allowBlank);
    if (!query) return values;
    return values.filter((value) => matchesQuery(optionLabel(value), query, false) || matchesQuery(value, query));
  }

  function placeFilterMenu(filter) {
    const rect = filter.root.getBoundingClientRect();
    const spaceBelow = window.innerHeight - rect.bottom;
    filter.menu.classList.toggle("is-up", spaceBelow < 240 && rect.top > spaceBelow);
  }

  function closeFilterMenu(filter) {
    filter.menu.hidden = true;
    filter.input.setAttribute("aria-expanded", "false");
    filter.highlight = -1;
  }

  function closeOtherMenus(except) {
    for (const filter of columnFilters) {
      if (filter !== except) closeFilterMenu(filter);
    }
  }

  function renderFilterOptions(filter) {
    const values = visibleFilterValues(filter);
    filter.options.replaceChildren();
    if (values.length === 0) {
      const empty = document.createElement("p");
      empty.className = "diag-filter-empty";
      empty.textContent = "No matching values.";
      filter.options.append(empty);
      return;
    }
    values.forEach((value, index) => {
      const option = document.createElement("div");
      option.className = "diag-filter-option";
      option.setAttribute("role", "option");
      option.setAttribute("aria-selected", String(filter.selected.has(value)));
      option.dataset.active = String(index === filter.highlight);
      option.dataset.value = value;
      const check = document.createElement("input");
      check.type = "checkbox";
      check.checked = filter.selected.has(value);
      check.tabIndex = -1;
      check.setAttribute("aria-label", `Select ${optionLabel(value)}`);
      const text = document.createElement("span");
      text.textContent = optionLabel(value);
      option.append(check, text);
      option.addEventListener("mousedown", (event) => {
        event.preventDefault();
      });
      option.addEventListener("click", (event) => {
        if (event.target === check || event.ctrlKey || event.metaKey) toggleFilterValue(filter, value);
        else if (event.shiftKey) selectFilterRange(filter, value);
        else selectFilterValue(filter, value);
      });
      check.addEventListener("click", (event) => {
        event.stopPropagation();
        toggleFilterValue(filter, value);
      });
      filter.options.append(option);
    });
  }

  function renderFilterChips(filter) {
    filter.chips.replaceChildren();
    const selected = [...filter.selected];
    for (const value of selected.slice(0, 2)) {
      const chip = document.createElement("span");
      chip.className = "diag-filter-chip";
      const text = document.createElement("span");
      text.textContent = optionLabel(value);
      const remove = document.createElement("button");
      remove.type = "button";
      remove.setAttribute("aria-label", `Remove ${optionLabel(value)}`);
      remove.textContent = "×";
      remove.addEventListener("click", (event) => {
        event.stopPropagation();
        filter.selected.delete(value);
        syncColumnFilter(filter);
        renderTable();
      });
      chip.append(text, remove);
      filter.chips.append(chip);
    }
    if (selected.length > 2) {
      const extra = document.createElement("span");
      extra.className = "diag-filter-chip";
      extra.textContent = `+${selected.length - 2}`;
      filter.chips.append(extra);
    }
    filter.input.placeholder = filter.selected.size ? "Add or search" : "All";
    filter.clearBtn.hidden = !filterIsActive(filter);
  }

  function renderActiveFilters() {
    activeFilters.replaceChildren();
    const chips = [];
    if (filterInput.value.trim()) chips.push({ label: `Search: ${filterInput.value.trim()}`, clear: () => { filterInput.value = ""; } });
    if (fromInput.value) chips.push({ label: "From time", clear: () => { fromInput.value = ""; activePreset = ""; updatePresetButtons(); } });
    if (toInput.value) chips.push({ label: "To time", clear: () => { toInput.value = ""; activePreset = ""; updatePresetButtons(); } });
    for (const filter of columnFilters) {
      if (filter.selected.size > 0) {
        chips.push({
          label: `${filter.label}: ${[...filter.selected].map(optionLabel).join(", ")}`,
          clear: () => clearColumnFilter(filter),
        });
      } else if (filter.input.value.trim()) {
        chips.push({
          label: `${filter.label}: ${filter.input.value.trim()}`,
          clear: () => clearColumnFilter(filter),
        });
      }
    }
    activeFilters.hidden = chips.length === 0;
    for (const chip of chips) {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = `${chip.label} ×`;
      button.setAttribute("aria-label", `Clear ${chip.label}`);
      button.addEventListener("click", () => {
        chip.clear();
        for (const filter of columnFilters) syncColumnFilter(filter);
        renderTable();
      });
      activeFilters.append(button);
    }
  }

  function syncColumnFilter(filter) {
    renderFilterChips(filter);
    if (!filter.menu.hidden) renderFilterOptions(filter);
  }

  function openFilterMenu(filter) {
    closeOtherMenus(filter);
    filter.menu.hidden = false;
    filter.input.setAttribute("aria-expanded", "true");
    placeFilterMenu(filter);
    renderFilterOptions(filter);
  }

  function selectFilterValue(filter, value) {
    filter.selected = new Set([value]);
    filter.input.value = "";
    syncColumnFilter(filter);
    closeFilterMenu(filter);
    renderTable();
  }

  function toggleFilterValue(filter, value) {
    if (filter.selected.has(value)) filter.selected.delete(value);
    else filter.selected.add(value);
    filter.input.value = "";
    syncColumnFilter(filter);
    openFilterMenu(filter);
    renderTable();
  }

  function selectFilterRange(filter, value) {
    const values = visibleFilterValues(filter);
    const current = values.indexOf(value);
    const anchor = values.findIndex((item) => filter.selected.has(item));
    if (current < 0) return;
    const start = Math.min(anchor < 0 ? current : anchor, current);
    const end = Math.max(anchor < 0 ? current : anchor, current);
    for (let index = start; index <= end; index += 1) filter.selected.add(values[index]);
    filter.input.value = "";
    syncColumnFilter(filter);
    openFilterMenu(filter);
    renderTable();
  }

  function selectAllFilterValues(filter) {
    for (const value of visibleFilterValues(filter)) filter.selected.add(value);
    filter.input.value = "";
    syncColumnFilter(filter);
    openFilterMenu(filter);
    renderTable();
  }

  function clearColumnFilter(filter) {
    filter.selected.clear();
    filter.input.value = "";
    syncColumnFilter(filter);
    closeFilterMenu(filter);
  }

  function fillFilterSuggestions(events) {
    for (const filter of columnFilters) {
      filter.values = uniqueValues(events.map(filter.getValue), filter.allowBlank);
      syncColumnFilter(filter);
    }
  }

  function cell(text, className) {
    const td = document.createElement("td");
    if (className) td.className = className;
    td.textContent = text;
    return td;
  }

  function renderTable() {
    visibleEvents = latestEvents.filter(matchesFilters).sort(compareEvents);
    list.replaceChildren();
    updateSortHeaders();
    renderActiveFilters();
    emptyFilter.hidden = true;
    const from = rangeBound(fromInput);
    const to = rangeBound(toInput);
    if (from != null && to != null && from > to) {
      tableWrap.hidden = latestEvents.length === 0;
      emptyFilter.hidden = latestEvents.length === 0;
      if (latestEvents.length === 0) {
        setStatus("No provider calls recorded yet.");
        return;
      }
      setStatus("The From time is after the To time.", "alert");
      emptyFilter.hidden = false;
      emptyFilter.textContent = "Choose a From time that is before the To time.";
      return;
    }
    emptyFilter.textContent = "No logs match these filters.";
    if (latestEvents.length === 0) {
      tableWrap.hidden = true;
      setStatus("No provider calls recorded yet.");
      return;
    }
    tableWrap.hidden = false;
    if (visibleEvents.length === 0) {
      emptyFilter.hidden = false;
      setStatus(`Showing 0 of ${latestEvents.length} recent provider call${latestEvents.length === 1 ? "" : "s"}.`);
      return;
    }
    const shown = visibleEvents.length;
    const total = latestEvents.length;
    setStatus(shown === total
      ? `${total} recent provider call${total === 1 ? "" : "s"}.`
      : `Showing ${shown} of ${total} recent provider call${total === 1 ? "" : "s"}.`);
    for (const event of visibleEvents) {
      const row = document.createElement("tr");
      const failed = event.outcome && event.outcome !== "ok";
      row.dataset.outcome = failed ? "failed" : "ok";
      const time = cell(formatTime(event.at) || event.at || "—", "diag-time");
      if (event.at) time.title = event.at;
      row.append(time);
      row.append(cell(event.call || "provider"));
      row.append(cell(event.actionId || "—", "diag-action"));
      row.append(cell(event.clientId || "—", "diag-client"));
      row.append(cell(event.status ? String(event.status) : "—", "diag-status"));
      const outcomeCell = document.createElement("td");
      const pill = document.createElement("span");
      pill.className = "diag-pill";
      pill.dataset.tone = failed ? "failed" : "ok";
      pill.textContent = event.outcome || "—";
      outcomeCell.append(pill);
      row.append(outcomeCell);
      row.append(cell(event.providerError || "—", "diag-error"));
      list.append(row);
    }
  }

  function render(events) {
    latestEvents = Array.isArray(events) ? events : [];
    fillFilterSuggestions(latestEvents);
    renderTable();
  }

  async function loadDiagnostics() {
    refreshButton.disabled = true;
    setStatus("Loading provider diagnostics…");
    try {
      const response = await fetch("/v1/admin/diagnostics", { cache: "no-store" });
      if (!response.ok) throw new Error(await responseErrorSafe(response));
      const body = await response.json();
      render(body.events);
    } catch (error) {
      latestEvents = [];
      visibleEvents = [];
      list.replaceChildren();
      tableWrap.hidden = true;
      emptyFilter.hidden = true;
      setStatus(error.message, "alert");
    } finally {
      refreshButton.disabled = false;
    }
  }

  async function copyDiagnostics() {
    const events = latestEvents.length === 0 ? latestEvents : visibleEvents;
    const text = latestEvents.length > 0 && events.length === 0
      ? "No logs match these filters."
      : diagnosticsText(events);
    try {
      if (!navigator.clipboard || !navigator.clipboard.writeText) {
        throw new Error("Copy is unavailable in this browser.");
      }
      await navigator.clipboard.writeText(text);
      if (events.length === 0) showToast("Copied provider diagnostics.");
      else if (events.length === latestEvents.length) showToast("Copied provider diagnostics.");
      else showToast(`Copied ${events.length} matching provider call${events.length === 1 ? "" : "s"}.`);
    } catch (error) {
      showToast(error.message || "Could not copy provider diagnostics.", "alert");
    }
  }

  async function responseErrorSafe(response) {
    try {
      const body = await response.json();
      return body.error?.message || `Request failed (${response.status}).`;
    } catch {
      return `Request failed (${response.status}).`;
    }
  }

  function clearFilters() {
    filterInput.value = "";
    fromInput.value = "";
    toInput.value = "";
    activePreset = "";
    updatePresetButtons();
    for (const filter of columnFilters) clearColumnFilter(filter);
    renderTable();
  }

  refreshButton.addEventListener("click", () => {
    loadDiagnostics();
  });
  copyButton.addEventListener("click", () => {
    copyDiagnostics();
  });
  clearButton.addEventListener("click", () => {
    clearFilters();
  });
  for (const control of [filterInput, fromInput, toInput]) {
    control.addEventListener("input", () => {
      if (control === fromInput || control === toInput) {
        activePreset = "";
        updatePresetButtons();
      }
      renderTable();
    });
    control.addEventListener("change", () => {
      if (control === fromInput || control === toInput) {
        activePreset = "";
        updatePresetButtons();
      }
      renderTable();
    });
  }
  for (const filter of columnFilters) {
    filter.input.addEventListener("focus", () => {
      openFilterMenu(filter);
    });
    filter.input.addEventListener("input", () => {
      if (filter.selected.size > 0 && filter.input.value.trim()) {
        filter.selected.clear();
      }
      openFilterMenu(filter);
      syncColumnFilter(filter);
      renderTable();
    });
    filter.input.addEventListener("keydown", (event) => {
      const values = visibleFilterValues(filter);
      if (event.key === "ArrowDown") {
        event.preventDefault();
        openFilterMenu(filter);
        filter.highlight = Math.min(values.length - 1, filter.highlight + 1);
        renderFilterOptions(filter);
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        openFilterMenu(filter);
        filter.highlight = Math.max(0, filter.highlight < 0 ? values.length - 1 : filter.highlight - 1);
        renderFilterOptions(filter);
      } else if (event.key === "Enter") {
        event.preventDefault();
        if (filter.highlight >= 0 && values[filter.highlight] != null) {
          if (event.ctrlKey || event.metaKey) toggleFilterValue(filter, values[filter.highlight]);
          else selectFilterValue(filter, values[filter.highlight]);
        } else {
          closeFilterMenu(filter);
          renderTable();
        }
      } else if (event.key === " ") {
        if (filter.highlight >= 0 && values[filter.highlight] != null) {
          event.preventDefault();
          toggleFilterValue(filter, values[filter.highlight]);
        }
      } else if (event.key === "Escape") {
        closeFilterMenu(filter);
      } else if (event.key === "Backspace" && !filter.input.value && filter.selected.size > 0) {
        const last = [...filter.selected].pop();
        filter.selected.delete(last);
        syncColumnFilter(filter);
        renderTable();
      }
    });
    filter.openBtn.addEventListener("click", (event) => {
      event.preventDefault();
      if (filter.menu.hidden) {
        openFilterMenu(filter);
        filter.input.focus();
      } else {
        closeFilterMenu(filter);
      }
    });
    filter.clearBtn.addEventListener("click", () => {
      clearColumnFilter(filter);
      renderTable();
    });
    filter.root.querySelector("[data-select-all]").addEventListener("click", () => {
      selectAllFilterValues(filter);
    });
    for (const button of filter.root.querySelectorAll("[data-clear]")) {
      if (button === filter.clearBtn) continue;
      button.addEventListener("click", () => {
        clearColumnFilter(filter);
        renderTable();
      });
    }
  }
  document.addEventListener("click", (event) => {
    for (const filter of columnFilters) {
      if (!filter.root.contains(event.target)) closeFilterMenu(filter);
    }
  });
  window.addEventListener("resize", () => {
    for (const filter of columnFilters) {
      if (!filter.menu.hidden) placeFilterMenu(filter);
    }
  });
  for (const button of presetButtons) {
    button.addEventListener("click", () => {
      applyPreset(button.dataset.range);
    });
  }
  for (const button of sortButtons) {
    button.addEventListener("click", () => {
      const nextKey = button.dataset.sort;
      if (sortKey === nextKey) sortDir = sortDir === "asc" ? "desc" : "asc";
      else {
        sortKey = nextKey;
        sortDir = nextKey === "at" || nextKey === "status" ? "desc" : "asc";
      }
      renderTable();
    });
  }
  if (settingsTab) {
    settingsTab.addEventListener("click", () => {
      loadDiagnostics();
    });
  }
})();
