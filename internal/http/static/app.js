const BASE = "";
const taxonomy = [];      // list of {id, name, parentId, category}
const byId = {};          // id -> skill
const profile = { skills: [], goal: null, gapOverrides: { added: [], removed: [] } };
const gap = { automatic: [], added: [], removed: [], effective: [] };

function cloneProfileState() { return JSON.parse(JSON.stringify(profile)); }
let goalTargets = [];   // local target skill ids being edited
let path = null;        // current PathView from /api/path
let previousPath = null;// snapshot before a profile/gap mutation (adaptation banner)
let agentConfig = { configured: false, provider: "", model: "", baseUrl: "" };
let planFingerprint = null;      // fingerprint of the last generated AI plan
let simulateFailure = false;     // failure toggle (not persisted)
let lastAIMode = null;           // last AI result mode: "ai" | "fallback" | null
let lastAIPlan = null;           // last AI plan result (session-only, Markdown export only)
const expandedProfileSkills = new Set(); // skillIds whose profile editor stays open across re-renders
const expandedPathSteps = new Set();     // skillIds whose study notes panel stays open across re-renders
let feedbackTimer = null;

// Global pending-request counter. fetchJSON is the single network choke
// point; every client call goes through it so the activity pill stays accurate.
let pendingRequests = 0;
const activityCopy = [
  "Syncing profile and goal...",
  "Analyzing skill gaps...",
  "Updating learning path...",
  "Waiting for AI Coach...",
];

function beginActivity() {
  pendingRequests++;
  renderActivity();
}

function endActivity() {
  pendingRequests = Math.max(0, pendingRequests - 1);
  renderActivity();
}

function renderActivity() {
  const pill = els.activityPill;
  const label = els.activityLabel;
  if (!pill || !label) return;
  const active = pendingRequests > 0;
  pill.classList.toggle("is-active", active);
  pill.setAttribute("aria-hidden", active ? "false" : "true");
  label.textContent = activityCopy[activeStepIndex] || activityCopy[0];
}

// @jsweb/ui reactive sidebar summary (CDN, D11/D13).
let summaryScope = null;
const summary = {
  goalText: "No goal set",
  readinessText: "0% ready",
  readinessValue: 0,
  gapText: "0 missing",
  progressText: "0 / 0 steps",
  progressValue: 0,
  aiText: "Not configured",
  openAISettings: function () {
    switchStep(3); // AI Coach step (1-based)
    const details = document.getElementById("ai-settings-details");
    if (details) details.open = true;
  },
};

const els = {
  feedback: document.getElementById("feedback"),
  activityPill: document.getElementById("activity-pill"),
  activityLabel: document.querySelector("#activity-pill .activity-label"),
  addSkillSearch: document.getElementById("add-skill-search"),
  addSkillBtn: document.getElementById("add-skill-btn"),
  taxSearch: document.getElementById("tax-search"),
  taxList: document.getElementById("tax-list"),
  taxBrowseAll: document.getElementById("tax-browse-all"),
  taxPill: document.getElementById("tax-pill"),
  profileList: document.getElementById("profile-list"),
  emptyProfile: document.getElementById("empty-profile"),
  goalType: document.getElementById("goal-type"),
  goalDescription: document.getElementById("goal-description"),
  goalTargetSearch: document.getElementById("goal-target-search"),
  goalTargetAdd: document.getElementById("goal-target-add"),
  goalTargetAddSuggest: document.getElementById("agent-suggest-skills"),
  goalTargets: document.getElementById("goal-targets"),
  goalTypeRole: document.getElementById("goal-type-role"),
  goalTypeProject: document.getElementById("goal-type-project"),
  goalTypeNewStack: document.getElementById("goal-type-new-stack"),
  gapEmpty: document.getElementById("gap-empty"),
  gapPanel: document.getElementById("gap-panel"),
  gapReadiness: document.getElementById("gap-readiness"),
  gapReadinessSub: document.getElementById("gap-readiness-sub"),
  gapMetricCard: document.getElementById("gap-metric-card"),
  gapFilters: document.getElementById("gap-filters"),
  gapMatrixDesc: document.getElementById("gap-matrix-desc"),
  gapMissing: document.getElementById("gap-missing"),
  gapMissingDetail: document.getElementById("gap-missing-detail"),
  gapEffort: document.getElementById("gap-effort"),
  gapEffortDetail: document.getElementById("gap-effort-detail"),
  gapFilterAll: document.getElementById("gap-filter-all"),
  gapFilterMissing: document.getElementById("gap-filter-missing"),
  gapFilterMatched: document.getElementById("gap-filter-matched"),
  matrixBody: document.getElementById("matrix-body"),
  gapAddSearch: document.getElementById("gap-add-search"),
  gapAddBtn: document.getElementById("gap-add-btn"),
  removedDisclosure: document.getElementById("removed-disclosure"),
  removedCount: document.getElementById("removed-count"),
  removedList: document.getElementById("removed-list"),
  // Dependency tree
  depCard: document.getElementById("dep-card"),
  depTree: document.getElementById("dep-tree"),
  depCount: document.getElementById("dep-count"),
  pathState: document.getElementById("path-state"),
  adaptationBanner: document.getElementById("adaptation-banner"),
  pathChip: document.getElementById("path-chip"),
  phases: document.getElementById("phases"),
  // Study plan export toolbar
  exportDownloadBtn: document.getElementById("export-download-btn"),
  exportCopyBtn: document.getElementById("export-copy-btn"),
  exportHint: document.getElementById("export-hint"),
  // Canvas head
  canvasTitle: document.getElementById("canvas-title"),
  canvasSub: document.getElementById("canvas-sub"),
  // AI config
  aiConfigStatus: document.getElementById("ai-config-status"),
  agentProvider: document.getElementById("agent-provider"),
  agentAPIKey: document.getElementById("agent-api-key"),
  agentKeyHint: document.getElementById("agent-key-hint"),
  agentModel: document.getElementById("agent-model"),
  agentBaseURLGroup: document.getElementById("agent-baseurl-group"),
  agentBaseURL: document.getElementById("agent-base-url"),
  agentBaseURLHint: document.getElementById("agent-baseurl-hint"),
  agentRicherBtn: document.getElementById("agent-richer-btn"),
  agentSaveBtn: document.getElementById("agent-save-btn"),
  agentClearBtn: document.getElementById("agent-clear-btn"),
  agentSimulate: document.getElementById("agent-simulate-failure"),
  // AI plan
  agentGeneratePlan: document.getElementById("agent-generate-plan"),
  planResult: document.getElementById("plan-result"),
  planModeBadge: document.getElementById("plan-mode-badge"),
  planFallbackReason: document.getElementById("plan-fallback-reason"),
  planRetry: document.getElementById("plan-retry"),
  planOutdated: document.getElementById("plan-outdated"),
  planSummary: document.getElementById("plan-summary"),
  planSteps: document.getElementById("plan-steps"),
  planMiniProject: document.getElementById("plan-mini-project"),
  planMasteryCheck: document.getElementById("plan-mastery-check"),
  planNextStep: document.getElementById("plan-next-step"),
  // AI suggestions
  agentSuggestions: document.getElementById("agent-suggestions"),
  suggestModeBadge: document.getElementById("suggest-mode-badge"),
  suggestFallbackReason: document.getElementById("suggest-fallback-reason"),
  suggestList: document.getElementById("suggest-list"),
  suggestRetry: document.getElementById("suggest-retry"),
  suggestDismissAll: document.getElementById("suggest-dismiss-all"),
  // AI replan
  agentExplainAdaptation: document.getElementById("agent-explain-adaptation"),
  replanResult: document.getElementById("replan-result"),
  replanModeBadge: document.getElementById("replan-mode-badge"),
  replanFallbackReason: document.getElementById("replan-fallback-reason"),
  replanRetry: document.getElementById("replan-retry"),
  replanSummary: document.getElementById("replan-summary"),
  replanImpact: document.getElementById("replan-impact"),
  replanNextFocus: document.getElementById("replan-next-focus"),
};

function pathLabel(id) {
  const parts = [];
  let cur = id;
  const seen = new Set();
  while (cur != null && !seen.has(cur)) {
    seen.add(cur);
    const s = byId[cur];
    if (!s) break;
    parts.unshift(s.name);
    cur = s.parentId == null ? null : s.parentId;
  }
  return parts.join(" › ");
}

function pathRoot(id) {
  const parts = pathLabel(id).split(" › ");
  return parts[0] || id;
}

function clearFeedback() {
  if (feedbackTimer) {
    clearTimeout(feedbackTimer);
    feedbackTimer = null;
  }
  const fb = els.feedback;
  fb.innerHTML = "";
  fb.className = "toast";
  fb.setAttribute("aria-hidden", "true");
}

function clearErrorFeedback() {
  if (els.feedback.getAttribute("role") === "alert" && els.feedback.getAttribute("aria-hidden") === "false") {
    clearFeedback();
  }
}

function showFeedback(kind, message, sticky = false) {
  if (!message) {
    clearFeedback();
    return;
  }
  if (feedbackTimer) {
    clearTimeout(feedbackTimer);
    feedbackTimer = null;
  }
  const fb = els.feedback;
  fb.innerHTML = "";
  const msgEl = document.createElement("span");
  msgEl.className = "toast-message";
  msgEl.textContent = message;
  fb.appendChild(msgEl);

  const dismissBtn = document.createElement("button");
  dismissBtn.type = "button";
  dismissBtn.className = "toast-dismiss";
  dismissBtn.setAttribute("aria-label", "Dismiss notification");
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = "close";
  dismissBtn.appendChild(icon);
  dismissBtn.addEventListener("click", clearFeedback);
  fb.appendChild(dismissBtn);

  fb.className = "toast " + kind;
  if (kind === "error") {
    fb.setAttribute("role", "alert");
    fb.setAttribute("aria-live", "assertive");
  } else if (kind === "success") {
    fb.setAttribute("role", "status");
    fb.setAttribute("aria-live", "polite");
  }
  fb.setAttribute("aria-hidden", "false");
  if (!sticky) {
    const delay = kind === "error" ? 6000 : 4000;
    feedbackTimer = setTimeout(clearFeedback, delay);
  }
}

// All client network calls go through fetchJSON so the global activity
// pill stays accurate for every read, mutation, and AI call.
async function fetchJSON(path, method, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  beginActivity();
  try {
    const res = await fetch(path, opts);
    let data = null;
    const ct = res.headers.get("content-type") || "";
    if (ct.indexOf("application/json") === 0) {
      data = await res.json();
    }
    if (res.ok) return { ok: true, status: res.status, data };
    const msg = data && data.error ? data.error.message : "request failed";
    const code = data && data.error ? data.error.code : "request_failed";
    return { ok: false, status: res.status, data, code, message: msg };
  } catch (err) {
    return { ok: false, message: err.message || "network error" };
  } finally {
    endActivity();
  }
}
function closeTaxonomyBrowser() {
  const browse = document.getElementById("tax-browse");
  if (browse) browse.classList.add("hidden");
  els.taxBrowseAll.setAttribute("aria-expanded", "false");
  els.taxSearch.value = "";
  renderTaxonomy();
}

function renderTaxonomy() {
  const q = els.taxSearch.value.toLowerCase();
  const list = els.taxList;
  list.innerHTML = "";
  let shown = 0;
  for (const s of taxonomy) {
    if (q && !s.name.toLowerCase().includes(q)) continue;
    const row = document.createElement("div");
    row.className = "skill-row";
    row.setAttribute("data-skill", "");
    const copy = document.createElement("div");
    copy.className = "copy";
    const strong = document.createElement("strong");
    strong.textContent = s.name;
    copy.appendChild(strong);
    const span = document.createElement("span");
    span.textContent = pathLabel(s.id);
    copy.appendChild(span);
    row.appendChild(copy);
    if (s.category) {
      const tag = document.createElement("span");
      tag.className = "tag";
      tag.textContent = s.category;
      row.appendChild(tag);
    }
    const btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = "+";
    btn.className = "add-btn";
    btn.setAttribute("aria-label", "Add " + s.name + " to profile");
    btn.onclick = async () => {
      const ok = await withBusy(btn, "Adding…", () => addProfileSkill(s.id))();
      if (ok) closeTaxonomyBrowser();
    };
    row.appendChild(btn);
    list.appendChild(row);
    shown++;
  }
  if (shown === 0) {
    const row = document.createElement("div");
    row.className = "skill-row empty-rows";
    row.textContent = "No matching skills.";
    list.appendChild(row);
  }
}

async function addProfileSkill(id) {
  if (profile.skills.some((sk) => sk.skillId === id)) return false;
  const candidate = cloneProfileState();
  candidate.skills.push({ skillId: id, level: "Beginner", years: 0, note: "" });
  expandedProfileSkills.add(id);
  const ok = await saveProfile(candidate);
  if (ok) {
    const sel = els.profileList.querySelector('[data-skill-id="' + id + '"] select');
    if (sel) sel.focus();
  }
  return ok;
}

function skillStatusIcon(sk) {
  const lvl = sk.level;
  if (lvl === "Beginner") return { char: "radio_button_checked", cls: "warning" };
  return { char: "check_circle", cls: "success" };
}

function renderProfile() {
  let focusSkillId = null;
  let focusField = null;
  const active = document.activeElement;
  if (active && els.profileList.contains(active) && active.dataset && active.dataset.field) {
    const rowEl = active.closest("[data-skill-id]");
    if (rowEl) {
      focusSkillId = rowEl.dataset.skillId;
      focusField = active.dataset.field;
    }
  }

  els.profileList.innerHTML = "";
  if (profile.skills.length === 0) {
    els.emptyProfile.style.display = "block";
  } else {
    els.emptyProfile.style.display = "none";
  }
  if (els.taxPill) els.taxPill.textContent = profile.skills.length + (profile.skills.length === 1 ? " skill" : " skills");
  for (const sk of profile.skills) {
    const s = byId[sk.skillId];
    if (!s) continue;
    const isExpanded = expandedProfileSkills.has(sk.skillId);
    const st = skillStatusIcon(sk);
    const row = document.createElement("div");
    row.className = "profile-row";
    row.dataset.skillId = String(sk.skillId);

    const line1 = document.createElement("div");
    line1.className = "profile-line profile-line-1";
    const icon = document.createElement("span");
    icon.className = "status-icon " + st.cls + " material-symbols-outlined";
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = st.char;
    line1.appendChild(icon);
    const name = document.createElement("span");
    name.className = "name";
    name.textContent = s.name;
    line1.appendChild(name);

    const pillBtn = document.createElement("button");
    pillBtn.type = "button";
    pillBtn.className = "level-pill";
    pillBtn.textContent = sk.level;
    pillBtn.setAttribute("aria-expanded", String(isExpanded));
    pillBtn.setAttribute("aria-label", "Edit " + s.name + " (" + sk.level + ")");
    line1.appendChild(pillBtn);

    const btnRem = document.createElement("button");
    btnRem.type = "button";
    btnRem.className = "remove-btn";
    btnRem.setAttribute("aria-label", "Remove " + s.name + " from profile");
    btnRem.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">close</span>';
    btnRem.onclick = (ev) => {
      ev.stopPropagation();
      const candidate = cloneProfileState();
      candidate.skills = candidate.skills.filter((x) => x.skillId !== sk.skillId);
      expandedProfileSkills.delete(sk.skillId);
      saveProfile(candidate);
    };
    line1.appendChild(btnRem);

    const line2 = document.createElement("div");
    line2.className = "profile-line profile-line-2" + (isExpanded ? "" : " hidden");

    const levelWrap = document.createElement("label");
    levelWrap.className = "profile-field profile-field-level";
    const levelLbl = document.createElement("span");
    levelLbl.className = "profile-field-label";
    levelLbl.textContent = "Level";
    levelWrap.appendChild(levelLbl);
    const sel = document.createElement("select");
    sel.dataset.field = "level";
    sel.setAttribute("aria-label", "Level for " + s.name);
    for (const lvl of ["Beginner", "Intermediate", "Advanced"]) {
      const o = document.createElement("option");
      o.value = lvl;
      o.textContent = lvl;
      if (o.value === sk.level) o.selected = true;
      sel.appendChild(o);
    }
    levelWrap.appendChild(sel);
    line2.appendChild(levelWrap);

    const yearsWrap = document.createElement("label");
    yearsWrap.className = "profile-field profile-field-years";
    const yearsLbl = document.createElement("span");
    yearsLbl.className = "profile-field-label";
    yearsLbl.textContent = "Years exp.";
    yearsWrap.appendChild(yearsLbl);
    const inYears = document.createElement("input");
    inYears.type = "number";
    inYears.min = "0";
    inYears.value = sk.years;
    inYears.dataset.field = "years";
    inYears.setAttribute("aria-label", "Years of experience for " + s.name);
    yearsWrap.appendChild(inYears);
    line2.appendChild(yearsWrap);

    const noteWrap = document.createElement("label");
    noteWrap.className = "profile-field profile-field-note";
    const noteLbl = document.createElement("span");
    noteLbl.className = "profile-field-label";
    noteLbl.textContent = "Note";
    noteWrap.appendChild(noteLbl);
    const inNote = document.createElement("input");
    inNote.type = "text";
    inNote.value = sk.note;
    inNote.placeholder = "Note…";
    inNote.dataset.field = "note";
    inNote.setAttribute("aria-label", "Note for " + s.name);
    noteWrap.appendChild(inNote);
    line2.appendChild(noteWrap);

    const doneBtn = document.createElement("button");
    doneBtn.type = "button";
    doneBtn.className = "btn ghost row-done";
    doneBtn.textContent = "Save";
    doneBtn.onclick = withBusy(doneBtn, "Saving…", async (ev) => {
      ev.stopPropagation();
      const level = sel.value;
      const years = inYears.value;
      const note = inNote.value;
      const candidate = cloneProfileState();
      const csk = candidate.skills.find((x) => x.skillId === sk.skillId);
      if (!csk) return;
      csk.level = level;
      csk.years = Math.max(0, parseInt(years, 10) || 0);
      csk.note = note;
      const ok = await saveProfile(candidate);
      if (ok) {
        expandedProfileSkills.delete(sk.skillId);
        renderProfile();
        const pill = els.profileList.querySelector(
          '[data-skill-id="' + sk.skillId + '"] .level-pill'
        );
        if (pill) pill.focus();
      } else {
        const row = els.profileList.querySelector('[data-skill-id="' + sk.skillId + '"]');
        if (row) {
          const fLevel = row.querySelector('[data-field="level"]');
          const fYears = row.querySelector('[data-field="years"]');
          const fNote = row.querySelector('[data-field="note"]');
          if (fLevel) fLevel.value = level;
          if (fYears) fYears.value = years;
          if (fNote) fNote.value = note;
        }
      }
    });
    line2.appendChild(doneBtn);

    function setExpanded(open) {
      if (open) expandedProfileSkills.add(sk.skillId);
      else expandedProfileSkills.delete(sk.skillId);
      line2.classList.toggle("hidden", !open);
      pillBtn.setAttribute("aria-expanded", String(open));
    }
    function toggleEdit() {
      setExpanded(!expandedProfileSkills.has(sk.skillId));
    }
    pillBtn.onclick = (ev) => {
      ev.stopPropagation();
      toggleEdit();
    };
    line1.onclick = () => {
      toggleEdit();
    };

    row.appendChild(line1);
    row.appendChild(line2);

    els.profileList.appendChild(row);
  }

  if (focusSkillId && focusField) {
    const target = els.profileList.querySelector(
      '[data-skill-id="' + focusSkillId + '"] [data-field="' + focusField + '"]'
    );
    if (target) target.focus();
  }
}

function renderGoalTargets() {
  els.goalTargets.innerHTML = "";
  for (const id of goalTargets) {
    const label = pathLabel(id);
    const chip = document.createElement("span");
    chip.className = "chip";
    const text = document.createElement("span");
    text.textContent = label;
    chip.appendChild(text);
    const b = document.createElement("button");
    b.type = "button";
    b.className = "chip-remove";
    b.setAttribute("aria-label", "Remove " + label);
    b.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">close</span>';
    b.onclick = (ev) => { ev.stopPropagation(); goalTargets = goalTargets.filter((x) => x !== id); renderGoalTargets(); };
    chip.appendChild(b);
    els.goalTargets.appendChild(chip);
  }
}
async function loadState() {
  showFeedback("", "");
  const taxRes = await fetchJSON("/api/taxonomy", "GET");
  if (!taxRes.ok) { showFeedback("error", "Failed to load taxonomy: " + taxRes.message); return; }
  taxonomy.length = 0;
  for (const s of taxRes.data.skills) { taxonomy.push(s); byId[s.id] = s; }
  renderTaxonomy();

  const profRes = await fetchJSON("/api/profile", "GET");
  if (!profRes.ok) { showFeedback("error", "Failed to load profile: " + profRes.message); return; }
  Object.assign(profile, profRes.data);
  if (!profile.skills) profile.skills = [];
  if (!profile.gapOverrides) profile.gapOverrides = { added: [], removed: [] };
  goalTargets.length = 0;
  if (profile.goal) {
    for (const id of profile.goal.targetSkills) goalTargets.push(id);
  }
  els.goalType.value = profile.goal ? profile.goal.type : "role";
  updateSegmented(els.goalType.value);
  els.goalDescription.value = profile.goal ? profile.goal.description : "";
  renderGoalTargets();
  renderProfile();

  previousPath = null; // fresh load: no adaptation banner
  initSummaryScope();
  await loadGap();
  await loadPath();
  await loadAgentConfig();
  renderSummary();
}

function updateSegmented(type) {
  els.goalTypeRole.classList.toggle("on", type === "role");
  els.goalTypeProject.classList.toggle("on", type === "project");
  els.goalTypeNewStack.classList.toggle("on", type === "new_stack");
}

async function loadAgentConfig() {
  const res = await fetchJSON("/api/agent/status", "GET");
  if (!res.ok) {
    showFeedback("error", "Failed to load agent status: " + res.message);
    return;
  }
  const st = res.data;
  agentConfig = {
    configured: !!st.configured,
    provider: st.provider || "",
    model: st.model || "",
    baseUrl: st.baseUrl || "",
    providers: st.providers || [],
  };
  els.aiConfigStatus.textContent = agentConfig.configured
    ? "Configured: " + agentConfig.provider + " (" + agentConfig.model + ")"
    : "Not configured";
  els.aiConfigStatus.classList.toggle("configured", agentConfig.configured);

  els.agentProvider.innerHTML = "";
  for (const p of agentConfig.providers) {
    const opt = document.createElement("option");
    opt.value = p.id;
    opt.textContent = p.label + (p.requiresBaseUrl ? " (base URL required)" : "");
    els.agentProvider.appendChild(opt);
  }
  els.agentProvider.value = agentConfig.provider || "gemini";
  updateProviderDefaults(els.agentProvider.value);

  if (agentConfig.model) {
    els.agentModel.value = agentConfig.model;
  }
  els.agentKeyHint.textContent = agentConfig.configured
    ? "Configured — leave blank to keep existing key"
    : "Required";
  els.agentAPIKey.value = ""; // never prefill
  els.agentBaseURL.value = agentConfig.baseUrl || "";
  els.agentSimulate.checked = simulateFailure;
  renderSummary();
}

function updateProviderDefaults(providerId) {
  const meta = agentConfig.providers.find((p) => p.id === providerId);
  let d;
  if (meta) {
    d = { model: meta.defaultModel, richer: meta.richerModel, baseUrl: meta.requiresBaseUrl };
  } else {
    const fallback = {
      gemini: { model: "gemini-4-hydrogen", richer: "gemini-4-neon", baseUrl: false },
      anthropic: { model: "claude-haiku-5-5", richer: "claude-sonnet-5-5", baseUrl: false },
      openai: { model: "gpt-6-luna", richer: "gpt-6.1-terra", baseUrl: false },
      custom: { model: "", richer: "", baseUrl: true },
    };
    d = fallback[providerId] || fallback.gemini;
  }
  if (!agentConfig.configured || providerId !== agentConfig.provider) {
    els.agentModel.value = d.model;
  }
  els.agentBaseURLGroup.classList.toggle("hidden", !d.baseUrl);
  const richerRow = els.agentRicherBtn.closest(".model-action-row") || els.agentRicherBtn;
  richerRow.classList.toggle("hidden", !d.richer);
  els.agentRicherBtn.title = d.richer ? "Switch to richer model: " + d.richer : "";
  renderSummary();
}

async function saveAgentConfig() {
  const provider = els.agentProvider.value;
  const body = {
    provider: provider,
    apiKey: els.agentAPIKey.value,
    model: els.agentModel.value,
    baseUrl: els.agentBaseURLGroup.classList.contains("hidden") ? "" : els.agentBaseURL.value,
  };
  const res = await fetchJSON("/api/agent/config", "PUT", body);
  if (!res.ok) {
    showFeedback("error", res.code || res.message || "Failed to save config");
    return;
  }
  agentConfig.configured = res.data.configured;
  agentConfig.provider = res.data.provider || "";
  agentConfig.model = res.data.model || "";
  agentConfig.baseUrl = res.data.baseUrl || "";
  els.aiConfigStatus.textContent = agentConfig.configured
    ? "Configured: " + agentConfig.provider + " (" + agentConfig.model + ")"
    : "Not configured";
  els.aiConfigStatus.classList.toggle("configured", agentConfig.configured);
  els.agentAPIKey.value = "";
  els.agentKeyHint.textContent = agentConfig.configured
    ? "Configured — leave blank to keep existing key"
    : "Required";
  showFeedback("success", "Agent config saved");
  await loadAgentConfig();
}

async function clearAgentConfig() {
  const res = await fetchJSON("/api/agent/config", "DELETE");
  if (!res.ok) {
    showFeedback("error", res.code || res.message || "Failed to clear config");
    return;
  }
  agentConfig = { configured: false, provider: "", model: "", baseUrl: "" };
  els.aiConfigStatus.textContent = "Not configured";
  els.aiConfigStatus.classList.remove("configured");
  els.agentAPIKey.value = "";
  els.agentKeyHint.textContent = "Required";
  showFeedback("success", "Agent config cleared");
  await loadAgentConfig();
}

async function loadGap() {
  const res = await fetchJSON("/api/gap", "GET");
  if (!res.ok) {
    if (res.status === 409) {
      els.gapPanel.classList.add("hidden");
      els.gapEmpty.style.display = "block";
      renderSummary();
      return;
    }
    showFeedback("error", "Failed to load gap: " + res.message);
    return;
  }
  Object.assign(gap, res.data);
  renderGap();
}

function renderGap() {
  const hasGoal = profile.goal != null;
  if (!hasGoal) {
    els.gapPanel.classList.add("hidden");
    els.gapMetricCard.classList.add("hidden");
    if (els.gapFilters) els.gapFilters.classList.add("hidden");
    els.gapEmpty.style.display = "block";
    renderSummary();
    renderDependencyTree();
    return;
  }
  els.gapEmpty.style.display = "none";
  els.gapMetricCard.classList.remove("hidden");
  if (els.gapFilters) els.gapFilters.classList.remove("hidden");
  els.gapPanel.classList.remove("hidden");
  if (els.gapMatrixDesc) {
    els.gapMatrixDesc.textContent = "Compared against " + (profile.goal.description || "your goal") + " target.";
  }
  renderGapMatrix();
  renderGapControls();
  renderSummary();
  renderDependencyTree();
}

function isStepCompleted(skillId) {
  return !!(path && Array.isArray(path.steps) && path.steps.some((s) => s.skill && s.skill.id === skillId && s.completed));
}

function skillProfileEntry(skillId) {
  if (!profile || !Array.isArray(profile.skills)) return null;
  for (const sk of profile.skills) {
    if (sk.skillId === skillId) return sk;
  }
  return null;
}

function canPromote(skillId) {
  const entry = skillProfileEntry(skillId);
  return entry === null || entry.level === "Beginner";
}

// Dependency tree (T5). depChildren maps a node id to its sorted child ids.
const depChildren = new Map();

function depStatus(id) {
  // SPEC E3.15 precedence: completed > matched > partial > removed > missing.
  if (isStepCompleted(id)) {
    return { key: "completed", label: "Completed in path", icon: "task_alt" };
  }
  const entry = skillProfileEntry(id);
  if (entry) {
    if (entry.level === "Intermediate" || entry.level === "Advanced") {
      return { key: "matched", label: "Matched", icon: "check_circle" };
    }
    if (entry.level === "Beginner") {
      return { key: "partial", label: "Partial", icon: "pending" };
    }
  }
  const removedIds = Array.isArray(gap.removed) ? gap.removed.map((r) => r.id) : [];
  if (removedIds.includes(id)) {
    return { key: "removed", label: "Removed from gap", icon: "remove_circle_outline" };
  }
  return { key: "missing", label: "Missing", icon: "error" };
}

function depCompare(a, b) {
  const sa = byId[a] || { name: String(a) };
  const sb = byId[b] || { name: String(b) };
  const na = sa.name.toLowerCase();
  const nb = sb.name.toLowerCase();
  if (na < nb) return -1;
  if (na > nb) return 1;
  return a - b;
}

function depSortIds(ids) {
  return ids.slice().sort(depCompare);
}

function buildDependencyForest() {
  depChildren.clear();
  if (!profile || !profile.goal || !gap || !byId) return { roots: [], count: 0 };

  const nodeSet = new Set();
  const seed = [];
  const addSeed = (id) => {
    if (!nodeSet.has(id)) {
      nodeSet.add(id);
      seed.push(id);
    }
  };

  // Seed: goal targets, manual additions, removed skills.
  if (Array.isArray(profile.goal.targetSkills)) {
    profile.goal.targetSkills.forEach(addSeed);
  }
  if (Array.isArray(gap.added)) {
    gap.added.forEach((a) => addSeed(a.id));
  }
  if (Array.isArray(gap.removed)) {
    gap.removed.forEach((r) => addSeed(r.id));
  }

  // Expand ancestors upward (cycle-safe).
  const visited = new Set(nodeSet);
  const stack = seed.slice();
  while (stack.length > 0) {
    const cur = stack.pop();
    const s = byId[cur];
    if (!s || s.parentId == null) continue;
    const parentId = s.parentId;
    if (!visited.has(parentId)) {
      visited.add(parentId);
      nodeSet.add(parentId);
      stack.push(parentId);
    }
  }

  // Build children map; roots = null-parent or parent outside the node set.
  const children = new Map();
  const roots = [];
  for (const id of nodeSet) {
    children.set(id, []);
  }
  for (const id of nodeSet) {
    const s = byId[id];
    const parentId = s ? s.parentId : null;
    if (parentId == null || !nodeSet.has(parentId)) {
      roots.push(id);
    } else {
      if (!children.has(parentId)) children.set(parentId, []);
      children.get(parentId).push(id);
    }
  }

  for (const id of nodeSet) {
    const kids = children.get(id);
    if (kids) {
      kids.sort(depCompare);
    }
    depChildren.set(id, children.get(id) || []);
  }

  return { roots: depSortIds(roots), count: nodeSet.size };
}

function renderDepNode(container, id) {
  const s = byId[id] || { id: id, name: String(id) };
  const st = depStatus(id);

  const li = document.createElement("li");
  li.className = "dep-node";
  li.setAttribute("role", "treeitem");

  const row = document.createElement("div");
  row.className = "dep-row";

  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined dep-icon " + st.key;
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = st.icon;
  row.appendChild(icon);

  const name = document.createElement("span");
  name.className = "dep-name";
  name.textContent = s.name;
  row.appendChild(name);

  const pill = document.createElement("span");
  pill.className = "status-pill " + st.key;
  pill.textContent = st.label;
  row.appendChild(pill);

  li.appendChild(row);

  const kids = depChildren.get(id) || [];
  if (kids.length > 0) {
    li.setAttribute("aria-expanded", "true");
    const childUl = document.createElement("ul");
    childUl.className = "dep-children";
    childUl.setAttribute("role", "group");
    for (const kid of kids) {
      renderDepNode(childUl, kid);
    }
    li.appendChild(childUl);
  }

  container.appendChild(li);
}

function renderDependencyTree() {
  if (!els || !els.depCard || !els.depTree || !els.depCount) return;
  if (!profile || !profile.goal || !gap) {
    els.depCard.classList.add("hidden");
    els.depTree.innerHTML = "";
    els.depCount.textContent = "0";
    return;
  }
  els.depCard.classList.remove("hidden");
  const forest = buildDependencyForest();
  els.depCount.textContent = String(forest.count);
  els.depTree.innerHTML = "";
  for (const id of forest.roots) {
    renderDepNode(els.depTree, id);
  }
}

function renderGapMatrix() {
  const targets = profile.goal ? profile.goal.targetSkills : [];
  const eff = gap.effective;

  // Union of target skills and the effective gap, deduped by id.
  const unionMap = new Map();
  for (const id of targets) unionMap.set(id, byId[id] || { id, name: String(id) });
  for (const s of eff) {
    if (!unionMap.has(s.id)) unionMap.set(s.id, s);
  }

  let matched = 0, partial = 0, missing = 0, matchedTargets = 0;
  const rows = [];
  for (const [id, s] of unionMap) {
    const sk = profile.skills.find((p) => p.skillId === id);
    const stepCompleted = isStepCompleted(id);
    const status = stepCompleted || (sk && sk.level !== "Beginner")
      ? "matched"
      : (!sk ? "missing" : "partial");
    if (status === "matched") matched++;
    else if (status === "partial") partial++;
    else missing++;
    if (targets.includes(id) && status === "matched") matchedTargets++;
    rows.push({ id, s, sk, stepCompleted, status });
  }

  const readiness = targets.length === 0 ? 0 : Math.round(matchedTargets / targets.length * 100);
  const hours = estimateHours(eff);
  const weeks = Math.ceil(hours / 4);
  const missingTotal = missing + partial;

  els.gapReadiness.textContent = readiness + "%";
  els.gapReadinessSub.textContent = matchedTargets + " of " + targets.length + " matched";
  els.gapMissing.textContent = missingTotal;
  els.gapMissingDetail.textContent = missing + " core · " + partial + " partial";
  els.gapEffort.textContent = hours + "h";
  els.gapEffortDetail.textContent = "~" + weeks + " " + (weeks === 1 ? "week" : "weeks") + " at 4h/wk";

  els.gapFilterAll.textContent = "All (" + rows.length + ")";
  els.gapFilterMissing.textContent = "Missing (" + missingTotal + ")";
  els.gapFilterMatched.textContent = "Matched (" + matched + ")";

  els.matrixBody.innerHTML = "";
  const activeFilter = document.querySelector('#gap-filter-all.on') ? 'all' :
                 document.querySelector('#gap-filter-missing.on') ? 'missing' : 'matched';
  let shownCount = 0;
  for (const { id, s, sk, stepCompleted, status } of rows) {
    let show = true;
    if (activeFilter === 'missing') show = status === "missing" || status === "partial";
    else if (activeFilter === 'matched') show = status === "matched";
    if (!show) continue;
    shownCount++;

    const inGap = eff.some((e) => e.id === id);
    const isTarget = targets.includes(id);
    const isManual = gap.added.some((a) => a.id === id);
    const isAutoPrereq = !isTarget && gap.automatic.some((a) => a.id === id);
    let qualifier = "";
    if (isManual) qualifier = "Added manually";
    else if (isAutoPrereq) qualifier = "Core prerequisite";
    else if (isTarget && status !== "matched") qualifier = "Target skill";

    const iconName = status === "missing" ? "error" : status === "partial" ? "pending" : "check_circle";
    const statusLabel = status.charAt(0).toUpperCase() + status.slice(1);
    const currentLabel = stepCompleted && (!sk || sk.level === "Beginner")
      ? (sk ? "Beginner (Completed)" : "Completed in path")
      : (sk ? sk.level : "None");

    const row = document.createElement("li");
    row.className = "matrix-row";
    row.setAttribute("data-status", status);

    const main = document.createElement("div");
    main.className = "matrix-row-main";

    const icon = document.createElement("span");
    icon.className = "matrix-icon material-symbols-outlined " + status;
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = iconName;
    main.appendChild(icon);

    const copy = document.createElement("div");
    copy.className = "matrix-row-copy";
    const nameEl = document.createElement("span");
    nameEl.className = "matrix-name";
    nameEl.textContent = s.name;
    copy.appendChild(nameEl);

    const subEl = document.createElement("span");
    subEl.className = "matrix-sub";
    subEl.textContent = "Current: " + currentLabel + " → Target: Intermediate" + (qualifier ? " · " + qualifier : "");
    copy.appendChild(subEl);

    main.appendChild(copy);
    row.appendChild(main);

    const actions = document.createElement("div");
    actions.className = "matrix-row-actions";

    const pill = document.createElement("span");
    pill.className = "status-pill " + status;
    pill.setAttribute("role", "status");
    pill.textContent = statusLabel;
    actions.appendChild(pill);

    if (inGap) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "row-remove";
      btn.setAttribute("aria-label", "Remove " + s.name + " from gap");
      btn.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">close</span>';
      btn.onclick = () => withBusy(btn, "…", () => removeFromGap(id))();
      actions.appendChild(btn);
    }

    row.appendChild(actions);
    els.matrixBody.appendChild(row);
  }
  if (shownCount === 0) {
    const emptyRow = document.createElement("li");
    emptyRow.className = "matrix-empty";
    emptyRow.textContent = rows.length === 0 ? "No required skills yet." : "No skills match this filter.";
    els.matrixBody.appendChild(emptyRow);
  }
}

function renderGapControls() {
  els.removedList.innerHTML = "";
  const count = gap.removed.length;
  if (els.removedCount) els.removedCount.textContent = String(count);
  if (els.removedDisclosure) {
    if (count === 0) {
      els.removedDisclosure.classList.add("hidden");
      els.removedDisclosure.open = false;
    } else {
      els.removedDisclosure.classList.remove("hidden");
    }
  }
  for (const s of gap.removed) {
    const li = document.createElement("li");
    li.className = "removed-row";
    const label = document.createElement("span");
    label.className = "removed-name";
    label.textContent = pathLabel(s.id);
    li.appendChild(label);
    const restore = document.createElement("button");
    restore.type = "button";
    restore.textContent = "Restore";
    restore.className = "btn secondary";
    restore.setAttribute("aria-label", "Restore " + pathLabel(s.id) + " to the gap");
    restore.onclick = () => withBusy(restore, "Restoring…", () => restoreRemoved(s.id))();
    li.appendChild(restore);
    els.removedList.appendChild(li);
  }
}

function estimateStepHours(item) {
  if (!item) return 0;
  let role = item.role;
  let studyFocus = item.studyFocus;
  if (!role) {
    const step = path && Array.isArray(path.steps)
      ? path.steps.find((s) => s.skill && s.skill.id === item.id)
      : null;
    if (step) {
      role = step.role;
      studyFocus = step.studyFocus;
    } else {
      const isTarget = profile && profile.goal && Array.isArray(profile.goal.targetSkills)
        && profile.goal.targetSkills.includes(item.id);
      const isManual = !isTarget && gap && Array.isArray(gap.added)
        && gap.added.some((a) => a.id === item.id);
      role = isTarget ? "target" : (isManual ? "manual" : "prerequisite");
    }
  }
  return studyFocus === "foundation" ? 3
    : role === "target" ? 5
    : (role === "prerequisite" || role === "manual") ? 4
    : 3;
}

function estimateHours(items) {
  if (!Array.isArray(items)) return 0;
  let total = 0;
  for (const item of items) {
    total += estimateStepHours(item);
  }
  return total;
}

async function loadPath() {
  const res = await fetchJSON("/api/path", "GET");
  if (!res.ok) {
    showFeedback("error", "Failed to load path: " + res.message);
    return;
  }
  path = res.data;
  renderPath();
  if (profile.goal && gap.effective && els.gapPanel && !els.gapPanel.classList.contains("hidden")) {
    renderGapMatrix();
  }
}

function renderPath() {
  const exportReady = !!(path && path.totalCount > 0);
  els.exportDownloadBtn.disabled = !exportReady;
  els.exportCopyBtn.disabled = !exportReady;
  els.exportHint.textContent = exportReady
    ? "Download or copy your learning path as Markdown."
    : "Set a goal and build a learning path to enable export.";
  if (!path) return;
  const state = path.state;

  let msg = "";
  switch (state) {
    case "no_goal":
      msg = "No goal set yet. Set a goal above to see your learning path.";
      break;
    case "empty_gap":
      msg = "Your goal is already met (0 missing skills). Expand the goal or add manual skills to the gap.";
      break;
    case "complete":
      msg = "Your learning path is complete (100%). No next step — consider updating your goal.";
      break;
  }
  els.pathState.textContent = msg;
  els.pathState.style.display = msg ? "block" : "none";

  const showSummary = state === "in_progress" || state === "complete";
  if (showSummary) {
    els.pathChip.textContent = path.completedCount + " of " + path.totalCount + " steps · " + path.percent + "%";
    renderPathPhases();
  } else {
    els.pathChip.textContent = "";
    els.phases.innerHTML = "";
  }
  renderSummary();
  renderDependencyTree();
}

function nextStepLabel() {
  if (!path || path.nextStepId == null) return "";
  for (const s of path.steps) {
    if (s.skill.id == path.nextStepId) {
      return "Next step: " + (s.path && s.path.length ? s.path.join(" › ") : s.skill.name);
    }
  }
  return "Next step: " + path.nextStepId;
}

async function promoteStep(skillId) {
  const res = await fetchJSON("/api/path/steps/" + skillId + "/promote", "POST");
  if (!res.ok) {
    showFeedback("error", res.message || "Could not promote skill");
    return false;
  }
  Object.assign(profile, res.data.profile);
  if (!profile.skills) profile.skills = [];
  if (!profile.gapOverrides) profile.gapOverrides = { added: [], removed: [] };
  Object.assign(gap, res.data.gap);
  path = res.data.path;
  goalTargets.length = 0;
  if (profile.goal) {
    for (const id of profile.goal.targetSkills) goalTargets.push(id);
  }
  renderProfile();
  renderGap();
  renderPath();
  renderSummary();
  checkPlanOutdated();
  const skill = byId[skillId];
  const skillName = skill ? skill.name : "Skill";
  showFeedback("success", skillName + " promoted to Intermediate");
  return true;
}

function renderPathPhases() {
  els.phases.innerHTML = "";
  if (!path || !path.steps) return;
  const steps = path.steps;
  // Group by taxonomy depth: Phase 1 = depth 0, Phase 2 = depth 1, Phase 3 = depth >= 2
  const phases = [[], [], []];
  for (const s of steps) {
    const depth = (s.path && s.path.length) ? s.path.length - 1 : 0;
    const idx = depth >= 2 ? 2 : depth;
    phases[idx].push(s);
  }
  let phaseNum = 1;
  let cumHours = 0;
  for (const phaseSteps of phases) {
    if (phaseSteps.length === 0) continue;
    const root = phaseSteps[0].path && phaseSteps[0].path.length ? phaseSteps[0].path[0] : "Skills";
    const hours = estimateHours(phaseSteps);
    cumHours += hours;
    const weeksStart = Math.ceil((cumHours - hours) / 4) + 1;
    const weeksEnd = Math.max(weeksStart, Math.ceil(cumHours / 4));
    const weekLabel = weeksStart === weeksEnd ? "Week " + weeksEnd : "Weeks " + weeksStart + "–" + weeksEnd;
    const phaseEl = document.createElement("div");
    phaseEl.className = "phase";
    const head = document.createElement("div");
    head.className = "phase-head";
    const title = document.createElement("span");
    title.className = "phase-title";
    title.textContent = "Phase " + phaseNum + " · " + root;
    const weeks = document.createElement("span");
    weeks.className = "phase-weeks";
    weeks.textContent = weekLabel;
    head.append(title, weeks);
    const listEl = document.createElement("ul");
    listEl.className = "phase-steps";
    phaseEl.append(head, listEl);
    for (const s of phaseSteps) {
      const completed = s.completed || false;
      const isNext = path.nextStepId == s.skill.id;
      const li = document.createElement("li");
      li.className = "path-step" + (completed ? " completed" : "") + (isNext ? " next" : "");
      const main = document.createElement("div");
      main.className = "path-main";
      const circle = document.createElement("span");
      circle.className = "completion-circle " + (completed ? "done" : "");
      circle.setAttribute("role", "checkbox");
      circle.setAttribute("aria-checked", String(completed));
      circle.setAttribute("aria-label", (completed ? "Mark incomplete: " : "Mark complete: ") + s.skill.name);
      circle.setAttribute("tabindex", "0");
      circle.textContent = completed ? "✓" : "";
      circle.onclick = () => updateStep(s.skill.id, !completed, s.note || "");
      circle.onkeydown = (ev) => {
        if (ev.key === " " || ev.key === "Enter") {
          ev.preventDefault();
          updateStep(s.skill.id, !completed, s.note || "");
        }
      };
      main.appendChild(circle);

      const text = document.createElement("div");
      text.className = "path-text";
      const titleRow = document.createElement("div");
      titleRow.className = "path-title-row";
      const label = document.createElement("span");
      label.className = "path-label";
      label.textContent = (s.path && s.path.length) ? s.path.join(" › ") : s.skill.name;
      titleRow.appendChild(label);
      if (isNext) {
        const nb = document.createElement("span");
        nb.className = "next-badge";
        nb.textContent = "Up next";
        titleRow.appendChild(nb);
      }
      text.appendChild(titleRow);
      const stepHours = estimateStepHours(s);
      const meta = document.createElement("span");
      meta.className = "path-meta";
      meta.textContent = stepHours + "h · " + s.studyFocus;
      if (s.pendingPrerequisites && s.pendingPrerequisites.length > 0) {
        meta.textContent += " · pending: " + s.pendingPrerequisites.map((p) => p.name).join(", ");
      }
      if (s.contextPrerequisites && s.contextPrerequisites.length > 0) {
        meta.textContent += " · outside gap: " + s.contextPrerequisites.map((p) => p.name).join(", ");
      }
      text.appendChild(meta);
      main.appendChild(text);
      li.appendChild(main);

      const actions = document.createElement("div");
      actions.className = "path-actions";
      const notes = Array.isArray(s.notes) ? s.notes : [];
      const isExpanded = expandedPathSteps.has(s.skill.id);
      const detailId = "step-detail-" + s.skill.id;
      const noteInputId = "step-note-input-" + s.skill.id;

      if (!isNext) {
        const tag = document.createElement("span");
        tag.className = "path-tag";
        tag.textContent = "#" + pathRoot(s.skill.id);
        actions.appendChild(tag);
      }

      if (completed && canPromote(s.skill.id)) {
        const promoteBtn = document.createElement("button");
        promoteBtn.type = "button";
        promoteBtn.className = "btn secondary btn-compact";
        promoteBtn.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">person_add</span> Promote';
        promoteBtn.setAttribute("aria-label", "Promote " + s.skill.name + " to Intermediate in your profile");
        promoteBtn.onclick = withBusy(promoteBtn, "Promoting…", () => promoteStep(s.skill.id));
        actions.appendChild(promoteBtn);
      }

      const noteTriggerBtn = document.createElement("button");
      noteTriggerBtn.type = "button";
      noteTriggerBtn.textContent = notes.length > 0 ? "Study notes (" + notes.length + ")" : "Add study note";
      noteTriggerBtn.className = isNext ? "btn primary start-btn" : "btn ghost step-note-btn";
      noteTriggerBtn.setAttribute("aria-expanded", String(isExpanded));
      noteTriggerBtn.setAttribute("aria-controls", detailId);
      actions.appendChild(noteTriggerBtn);
      li.appendChild(actions);

      const detail = document.createElement("div");
      detail.id = detailId;
      detail.className = "step-detail" + (isExpanded ? "" : " hidden");

      const detailInner = document.createElement("div");
      detailInner.className = "step-detail-inner";

      const composer = document.createElement("div");
      composer.className = "step-note-composer";

      const noteLbl = document.createElement("label");
      noteLbl.className = "detail-label";
      noteLbl.htmlFor = noteInputId;
      noteLbl.textContent = "NEW STUDY NOTE";
      composer.appendChild(noteLbl);

      const noteInp = document.createElement("input");
      noteInp.id = noteInputId;
      noteInp.type = "text";
      noteInp.className = "path-note-input";
      noteInp.placeholder = "Log a takeaway, resource, or milestone…";
      noteInp.maxLength = 280;
      noteInp.oninput = () => clearErrorFeedback();
      composer.appendChild(noteInp);

      const detailActions = document.createElement("div");
      detailActions.className = "step-detail-actions";

      const saveBtn = document.createElement("button");
      saveBtn.type = "button";
      saveBtn.className = "btn step-save-note";
      saveBtn.textContent = "Save note";
      detailActions.appendChild(saveBtn);

      const mcBtn = document.createElement("button");
      mcBtn.type = "button";
      if (completed) {
        mcBtn.className = "btn ghost step-reopen-btn";
        mcBtn.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">undo</span> Reopen skill';
        mcBtn.setAttribute("aria-label", "Reopen skill: " + s.skill.name);
      } else {
        mcBtn.className = "btn step-complete-btn";
        mcBtn.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">check_circle</span> Complete skill';
        mcBtn.setAttribute("aria-label", "Complete skill: " + s.skill.name);
      }
      detailActions.appendChild(mcBtn);

      composer.appendChild(detailActions);
      detailInner.appendChild(composer);

      if (notes.length === 0) {
        const emptyHint = document.createElement("p");
        emptyHint.className = "step-notes-empty";
        emptyHint.textContent = "No study notes yet. Save a note to track your progress.";
        detailInner.appendChild(emptyHint);
      } else {
        const timeline = document.createElement("ol");
        timeline.className = "step-notes-timeline";
        timeline.setAttribute("aria-label", "Study notes for " + s.skill.name);
        for (const n of notes) {
          const item = document.createElement("li");
          item.className = "step-note-item";
          const formattedTime = formatNoteTime(n.createdAt);
          if (formattedTime) {
            const timeEl = document.createElement("time");
            timeEl.className = "step-note-time";
            timeEl.dateTime = n.createdAt;
            timeEl.textContent = formattedTime;
            item.appendChild(timeEl);
          }
          const bodyEl = document.createElement("p");
          bodyEl.className = "step-note-text";
          bodyEl.textContent = n.text || "";
          item.appendChild(bodyEl);
          timeline.appendChild(item);
        }
        detailInner.appendChild(timeline);
      }

      detail.appendChild(detailInner);
      li.appendChild(detail);

      function setExpanded(open) {
        if (open) expandedPathSteps.add(s.skill.id);
        else expandedPathSteps.delete(s.skill.id);
        detail.classList.toggle("hidden", !open);
        noteTriggerBtn.setAttribute("aria-expanded", String(open));
      }

      noteTriggerBtn.onclick = () => {
        const nextOpen = !expandedPathSteps.has(s.skill.id);
        setExpanded(nextOpen);
        if (nextOpen) noteInp.focus();
      };

      label.style.cursor = "pointer";
      label.onclick = () => setExpanded(!expandedPathSteps.has(s.skill.id));

      const doSaveNote = withBusy(saveBtn, "Saving…", async () => {
        const ok = await addStepNote(s.skill.id, noteInp.value);
        if (ok) {
          noteInp.value = "";
        } else {
          noteInp.focus();
        }
      });
      saveBtn.onclick = doSaveNote;
      noteInp.onkeydown = (ev) => {
        if (ev.key === "Enter") {
          ev.preventDefault();
          doSaveNote(ev);
        }
      };

      mcBtn.onclick = withBusy(mcBtn, completed ? "Updating…" : "Completing…", () =>
        updateStep(s.skill.id, !completed, s.note || "")
      );

      listEl.appendChild(li);
    }
    els.phases.appendChild(phaseEl);
    phaseNum++;
  }
}

// ===== Study plan Markdown export (T3) =====

function readinessStats() {
  // Same matched rule as renderSummary / renderGapMatrix:
  // a target counts as matched if profile level !== "Beginner" or the step is completed.
  const targets = profile.goal && Array.isArray(profile.goal.targetSkills) ? profile.goal.targetSkills : [];
  let matched = 0;
  for (const id of targets) {
    const sk = profile.skills.find((p) => p.skillId === id);
    if ((sk && sk.level !== "Beginner") || isStepCompleted(id)) matched++;
  }
  const total = targets.length;
  const percent = total === 0 ? 0 : Math.round(matched / total * 100);
  return { matched: matched, total: total, percent: percent };
}

function goalTypeLabel(type) {
  if (type === "project") return "Project";
  if (type === "new_stack") return "New Stack";
  return "Role";
}

function phaseGroups(steps) {
  // Same depth-based phases as renderPathPhases:
  // bucket 0 = depth 0, bucket 1 = depth 1, bucket 2 = depth >= 2.
  const groups = [[], [], []];
  for (const s of steps) {
    const depth = (s.path && s.path.length) ? s.path.length - 1 : 0;
    const idx = depth >= 2 ? 2 : depth;
    groups[idx].push(s);
  }
  return groups;
}

function slugifyGoal(desc) {
  let slug = String(desc || "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  if (slug.length > 40) {
    slug = slug.slice(0, 40).replace(/-+$/, "");
  }
  return slug || "study-plan";
}

function buildStudyPlanMarkdown() {
  if (!profile || !profile.goal || !path || !path.steps || path.totalCount === 0) return "";

  const goal = profile.goal;
  const stats = readinessStats();
  const completed = path.completedCount || 0;
  const totalSteps = path.totalCount || 0;
  const percent = path.percent || 0;
  const gapCount = (gap && Array.isArray(gap.effective)) ? gap.effective.length : 0;

  const lines = [];
  lines.push("# Learning Plan: " + (goal.description || ""));
  lines.push("");
  lines.push("> Goal type: " + goalTypeLabel(goal.type));
  lines.push("");
  lines.push("## Summary");
  lines.push("");
  lines.push("- Readiness: " + stats.matched + " of " + stats.total + " targets matched (" + stats.percent + "%)");
  lines.push("- Path progress: " + completed + " of " + totalSteps + " steps completed (" + percent + "%)");
  lines.push("- Gap: " + gapCount + " skills missing");
  if (lastAIPlan) {
    lines.push("- AI plan: " + (lastAIPlan.mode === "ai" ? "AI-Enhanced" : "Deterministic Fallback"));
  }
  lines.push("");

  lines.push("## Current Skills");
  lines.push("");
  if (profile.skills && profile.skills.length > 0) {
    for (const sk of profile.skills) {
      const s = byId[sk.skillId];
      const name = s ? s.name : String(sk.skillId);
      let bullet = "- " + name + " — " + sk.level + " (" + (sk.years || 0) + " " + ((sk.years || 0) === 1 ? "year" : "years") + ")";
      if (sk.note) bullet += " · " + sk.note;
      lines.push(bullet);
    }
  } else {
    lines.push("- None yet.");
  }
  lines.push("");

  lines.push("## Learning Path");
  lines.push("");
  const groups = phaseGroups(path.steps);
  let phaseNum = 0;
  let hasSteps = false;
  for (const group of groups) {
    if (group.length === 0) continue;
    phaseNum++;
    const root = group[0].path && group[0].path.length ? group[0].path[0] : "Skills";
    lines.push("### Phase " + phaseNum + " · " + root);
    lines.push("");
    for (const s of group) {
      hasSteps = true;
      const completedStep = s.completed || false;
      const stepHours = estimateStepHours(s);
      const stepLabel = s.skill && s.skill.name ? s.skill.name : "Skill";
      let meta = stepHours + "h · " + s.role + " · " + s.studyFocus;
      if (s.pendingPrerequisites && s.pendingPrerequisites.length > 0) {
        meta += " · pending: " + s.pendingPrerequisites.map((p) => p.name).join(", ");
      }
      lines.push("- [" + (completedStep ? "x" : " ") + "] **" + stepLabel + "** — " + meta);
      const notes = Array.isArray(s.notes) ? s.notes : [];
      if (notes.length > 0) {
        const ordered = notes.slice().sort((a, b) => {
          const ta = a.createdAt ? new Date(a.createdAt).getTime() : 0;
          const tb = b.createdAt ? new Date(b.createdAt).getTime() : 0;
          return tb - ta;
        });
        lines.push("  - Study notes:");
        for (const n of ordered) {
          const when = formatNoteTime(n.createdAt);
          if (when) {
            lines.push("    - **" + when + "** — " + (n.text || ""));
          } else {
            lines.push("    - " + (n.text || ""));
          }
        }
      }
      lines.push("");
    }
  }
  if (!hasSteps) {
    lines.push("- No steps yet.");
  }

  if (lastAIPlan) {
    lines.push("## AI Strategy");
    lines.push("");
    if (els.planOutdated && !els.planOutdated.classList.contains("hidden")) {
      lines.push("> AI guidance may be outdated — regenerate after profile or path changes.");
      lines.push("");
    }
    lines.push("Mode: " + (lastAIPlan.mode === "ai" ? "AI-Enhanced" : "Deterministic Fallback"));
    if (lastAIPlan.fallbackReason) {
      lines.push("Fallback reason: " + lastAIPlan.fallbackReason);
    }
    lines.push("");
    lines.push("Summary: " + (lastAIPlan.summary || ""));
    lines.push("");
    const planSteps = Array.isArray(lastAIPlan.steps) ? lastAIPlan.steps : [];
    for (const st of planSteps) {
      const skillName = (st.skill && st.skill.name) || "";
      const head = (st.path && st.path.length ? st.path.join(" › ") : skillName) || "Step";
      lines.push("#### " + head);
      lines.push("");
      if (st.studyFocus) lines.push("- Study focus: " + st.studyFocus);
      if (st.exercise) lines.push("- Exercise: " + st.exercise);
      if (st.masteryCheck) lines.push("- Mastery check: " + st.masteryCheck);
      lines.push("");
    }
    if (lastAIPlan.miniProject) {
      lines.push("## Mini-project");
      lines.push("");
      lines.push(lastAIPlan.miniProject);
      lines.push("");
    }
    if (lastAIPlan.masteryCheck) {
      lines.push("## Mastery check");
      lines.push("");
      lines.push(lastAIPlan.masteryCheck);
      lines.push("");
    }
    if (lastAIPlan.nextStepGuidance) {
      lines.push("## Next step");
      lines.push("");
      lines.push(lastAIPlan.nextStepGuidance);
      lines.push("");
    }
  }

  return lines.join("\n").replace(/\n+$/, "") + "\n";
}

async function downloadStudyPlan() {
  const md = buildStudyPlanMarkdown();
  if (!md) {
    showFeedback("error", "Nothing to export yet. Set a goal and build a learning path first.");
    return;
  }
  const slug = slugifyGoal(profile.goal && profile.goal.description ? profile.goal.description : "");
  const fileName = "pathflow-study-plan-" + slug + ".md";
  const blob = new Blob([md], { type: "text/markdown;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = fileName;
  anchor.style.display = "none";
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  URL.revokeObjectURL(url);
  showFeedback("success", "Study plan downloaded as " + fileName);
}

async function copyStudyPlan() {
  const md = buildStudyPlanMarkdown();
  if (!md) {
    showFeedback("error", "Nothing to export yet. Set a goal and build a learning path first.");
    return;
  }
  try {
    await navigator.clipboard.writeText(md);
    showFeedback("success", "Study plan copied to clipboard");
    return;
  } catch (err) {
    // Fallback for hosts without the Clipboard API (non-secure contexts, older browsers).
    try {
      const textarea = document.createElement("textarea");
      textarea.value = md;
      textarea.style.position = "fixed";
      textarea.style.left = "-9999px";
      textarea.style.top = "-9999px";
      document.body.appendChild(textarea);
      textarea.focus();
      textarea.select();
      const ok = document.execCommand("copy");
      document.body.removeChild(textarea);
      if (ok) {
        showFeedback("success", "Study plan copied to clipboard");
        return;
      }
      throw new Error("execCommand copy failed");
    } catch (copyErr) {
      showFeedback("error", "Failed to copy to clipboard: " + (copyErr && copyErr.message ? copyErr.message : String(copyErr)));
    }
  }
}

function formatNoteTime(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const opts = {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  };
  if (d.getFullYear() !== new Date().getFullYear()) {
    opts.year = "numeric";
  }
  return d.toLocaleString(undefined, opts);
}

async function addStepNote(id, text) {
  const trimmed = (text || "").trim();
  if (!trimmed) {
    showFeedback("error", "Please enter a study note before saving");
    return false;
  }
  const res = await fetchJSON("/api/path/steps/" + id + "/notes", "POST", { text: trimmed });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to save study note");
    return false;
  }
  path = res.data;
  expandedPathSteps.add(id);
  renderPath();
  renderSummary();
  showFeedback("success", "Study note saved");
  checkPlanOutdated();
  return true;
}
async function updateStep(id, completed, note) {
  const res = await fetchJSON("/api/path/steps/" + id, "PUT", { completed: completed, note: note });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to update step");
    return;
  }
  path = res.data;
  renderPath();
  if (profile.goal && gap.effective && els.gapPanel && !els.gapPanel.classList.contains("hidden")) {
    renderGapMatrix();
  }
  renderSummary();
  showFeedback("success", "Step updated");
  checkPlanOutdated();
}

function showAdaptationBanner() {
  if (!previousPath || !path) return;
  const oldIds = new Set((previousPath.steps || []).map((s) => s.skill.id));
  const newIds = new Set((path.steps || []).map((s) => s.skill.id));
  const added = path.steps.filter((s) => !oldIds.has(s.skill.id));
  const removed = previousPath.steps.filter((s) => !newIds.has(s.skill.id));
  const keptCompleted = path.steps.filter((s) => s.completed && oldIds.has(s.skill.id));
  const archivedCompleted = previousPath.steps.filter((s) => s.completed && !newIds.has(s.skill.id));

  if (added.length === 0 && removed.length === 0 && archivedCompleted.length === 0) {
    els.adaptationBanner.style.display = "none";
    return;
  }
  const parts = [];
  if (added.length) parts.push(added.length + " added");
  if (removed.length) parts.push(removed.length + " removed");
  if (keptCompleted.length) parts.push(keptCompleted.length + " kept completed");
  if (archivedCompleted.length) parts.push(archivedCompleted.length + " archived (progress kept)");
  els.adaptationBanner.textContent = "Path adapted: " + parts.join(", ") + ".";
  els.adaptationBanner.className = "feedback";
  els.adaptationBanner.style.display = "block";
}

async function removeFromGap(id) {
  const nextRemoved = [...new Set([...profile.gapOverrides.removed, id])];
  await saveOverrides(profile.gapOverrides.added, nextRemoved);
}

async function addToGap(id) {
  const nextAdded = [...new Set([...profile.gapOverrides.added, id])];
  await saveOverrides(nextAdded, profile.gapOverrides.removed);
}

async function saveOverrides(added, removed) {
  previousPath = path ? JSON.parse(JSON.stringify(path)) : null;
  const res = await fetchJSON("/api/gap/overrides", "PUT", { added, removed });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to save gap overrides");
    return;
  }
  showFeedback("success", "Gap updated");
  profile.gapOverrides.added = res.data.added.map((s) => s.id);
  profile.gapOverrides.removed = res.data.removed.map((s) => s.id);
  await loadGap();
  await loadPath();
  showAdaptationBanner();
  checkPlanOutdated();
}

function doSaveProfile(button) {
  const type = els.goalType.value;
  const description = els.goalDescription.value.trim();
  if (!description) { showFeedback("error", "Goal description is required"); return false; }
  const candidate = cloneProfileState();
  candidate.goal = { type, description, targetSkills: goalTargets.slice() };
  return withBusy(button, "Saving…", () => saveProfile(candidate))();
}

async function saveProfile(candidate) {
  const p = candidate || cloneProfileState();
  previousPath = path ? JSON.parse(JSON.stringify(path)) : null;
  const goal = p.goal
    ? {
        type: p.goal.type,
        description: p.goal.description,
        targetSkills: p.goal.targetSkills,
      }
    : null;
  const res = await fetchJSON("/api/profile", "PUT", { skills: p.skills, goal });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to save profile");
    renderProfile();
    return false;
  }
  showFeedback("success", "Profile saved");
  Object.assign(profile, res.data);
  if (!profile.skills) profile.skills = [];
  if (!profile.gapOverrides) profile.gapOverrides = { added: [], removed: [] };
  goalTargets.length = 0;
  if (profile.goal) {
    for (const id of profile.goal.targetSkills) goalTargets.push(id);
  }
  renderGoalTargets();
  renderProfile();
  await loadGap();
  await loadPath();
  showAdaptationBanner();
  checkPlanOutdated();
  renderSummary();
  return true;
}

async function restoreRemoved(id) {
  const nextRemoved = profile.gapOverrides.removed.filter((x) => x !== id);
  if (nextRemoved.length === profile.gapOverrides.removed.length) return; // not removed
  await saveOverrides(profile.gapOverrides.added, nextRemoved);
  showFeedback("success", "Restored " + pathLabel(id));
}

// ===== AI agent helpers =====

function modeBadge(el, mode) {
  el.textContent = mode === "ai" ? "AI-Enhanced" : "Deterministic Fallback";
  el.className = "mode-badge " + mode;
}

function scrollResultIntoView(el) {
  if (!el || typeof el.scrollIntoView !== "function") return;
  const scroll = () => {
    const reducedMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollIntoView({ behavior: reducedMotion ? "auto" : "smooth", block: "start" });
  };
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(scroll);
  } else {
    scroll();
  }
}

function renderPlanSteps(steps) {
  els.planSteps.innerHTML = "";
  steps.forEach((st, idx) => {
    const li = document.createElement("li");
    li.className = "plan-step-row";

    const head = document.createElement("div");
    head.className = "plan-step-head";

    const num = document.createElement("span");
    num.className = "plan-step-num";
    num.textContent = String(idx + 1).padStart(2, "0");
    head.appendChild(num);

    const title = document.createElement("div");
    title.className = "plan-step-title";
    const skillName = (st.skill && st.skill.name) || "";
    title.textContent = skillName + (st.path && st.path.length ? " (" + st.path.join(" › ") + ")" : "");
    head.appendChild(title);

    li.appendChild(head);

    const details = document.createElement("div");
    details.className = "plan-step-details";
    const rows = [
      ["Study focus", st.studyFocus],
      ["Exercise", st.exercise],
      ["Mastery check", st.masteryCheck],
    ];
    for (const [label, value] of rows) {
      if (!value) continue;
      const row = document.createElement("div");
      row.className = "plan-step-detail";

      const labelEl = document.createElement("span");
      labelEl.className = "plan-step-label";
      labelEl.textContent = label;

      const valueEl = document.createElement("span");
      valueEl.className = "plan-step-value";
      valueEl.textContent = value;

      row.appendChild(labelEl);
      row.appendChild(valueEl);
      details.appendChild(row);
    }

    li.appendChild(details);
    els.planSteps.appendChild(li);
  });
}

async function fetchAgentWithFallback(endpoint, body) {
  const res = await fetchJSON(endpoint, "POST", body);
  if (res.ok) return res;
  showFeedback("error", res.message || res.code || "Request failed");
  // Network error (no status) or 4xx client error: do not retry.
  if (!res.status || (res.status >= 400 && res.status < 500)) return res;
  // Retry only on 5xx, and not when simulateFailure is already set.
  if (body && body.simulateFailure) return res;
  return fetchJSON(endpoint, "POST", { ...body, simulateFailure: true });
}

async function generatePlan() {
  const body = { simulateFailure: simulateFailure };
  const res = await fetchAgentWithFallback("/api/agent/plan", body);
  if (!res.ok) return;
  const r = res.data;
  els.replanResult.classList.add("hidden");
  els.planResult.classList.remove("hidden");
  els.planOutdated.classList.add("hidden");
  modeBadge(els.planModeBadge, r.mode);
  els.planFallbackReason.textContent = r.fallbackReason || "";
  els.planFallbackReason.style.display = r.fallbackReason ? "block" : "none";
  planFingerprint = r.fingerprint || null;
  lastAIPlan = r;
  lastAIMode = r.mode;
  renderSummary();
  els.planSummary.textContent = r.summary || "";
  renderPlanSteps(r.steps || []);
  els.planMiniProject.textContent = r.miniProject || "";
  els.planMasteryCheck.textContent = r.masteryCheck || "";
  els.planNextStep.textContent = r.nextStepGuidance || "";
  scrollResultIntoView(els.planResult);
}

function removeSuggestionRow(li) {
  li.remove();
  if (els.suggestList.children.length === 0) {
    els.agentSuggestions.classList.add("hidden");
  }
}

async function suggestSkills() {
  // Drop the previous result immediately so it does not linger while the new
  // suggestion request is in flight.
  els.suggestList.innerHTML = "";
  els.agentSuggestions.classList.add("hidden");
  const desc = els.goalDescription.value.trim();
  const body = { goalType: els.goalType.value, description: desc, simulateFailure: simulateFailure };
  const res = await fetchAgentWithFallback("/api/agent/suggest-skills", body);
  if (!res.ok) return;
  const r = res.data;
  els.agentSuggestions.classList.remove("hidden");
  modeBadge(els.suggestModeBadge, r.mode);
  els.suggestFallbackReason.textContent = r.fallbackReason || "";
  els.suggestFallbackReason.style.display = r.fallbackReason ? "block" : "none";
  lastAIMode = r.mode;
  renderSummary();
  els.suggestList.innerHTML = "";
  for (const s of (r.suggestions || [])) {
    const displayName = s.path && s.path.length ? s.path.join(" › ") : s.skill.name;
    const skillLabel = (s.skill && s.skill.name) || displayName;

    const li = document.createElement("li");
    li.className = "suggest-row";

    const copy = document.createElement("div");
    copy.className = "suggest-copy";

    const nameEl = document.createElement("span");
    nameEl.className = "suggest-name";
    nameEl.textContent = displayName;
    copy.appendChild(nameEl);

    if (s.rationale) {
      const rationaleEl = document.createElement("span");
      rationaleEl.className = "suggest-rationale";
      rationaleEl.textContent = s.rationale;
      copy.appendChild(rationaleEl);
    }

    const actions = document.createElement("div");
    actions.className = "suggest-actions";

    const accept = document.createElement("button");
    accept.type = "button";
    accept.textContent = "Accept";
    accept.className = "btn suggest-accept";
    accept.setAttribute("aria-label", "Accept " + skillLabel);
    accept.addEventListener("click", () => {
      if (!goalTargets.includes(s.skill.id)) goalTargets.push(s.skill.id);
      renderGoalTargets();
      removeSuggestionRow(li);
    });
    actions.appendChild(accept);

    const dismiss = document.createElement("button");
    dismiss.type = "button";
    dismiss.textContent = "Dismiss";
    dismiss.className = "btn ghost suggest-dismiss";
    dismiss.setAttribute("aria-label", "Dismiss " + skillLabel);
    dismiss.addEventListener("click", () => {
      removeSuggestionRow(li);
    });
    actions.appendChild(dismiss);

    li.appendChild(copy);
    li.appendChild(actions);
    els.suggestList.appendChild(li);
  }
}

async function explainAdaptation() {
  let adaptation = null;
  if (previousPath && path) {
    const oldIds = new Set((previousPath.steps || []).map((s) => s.skill.id));
    const newIds = new Set((path.steps || []).map((s) => s.skill.id));
    const added = path.steps.filter((s) => !oldIds.has(s.skill.id)).length;
    const removed = previousPath.steps.filter((s) => !newIds.has(s.skill.id)).length;
    const keptCompleted = path.steps.filter((s) => s.completed && oldIds.has(s.skill.id)).length;
    const archivedCompleted = previousPath.steps.filter((s) => s.completed && !newIds.has(s.skill.id)).length;
    adaptation = { added, removed, keptCompleted, archivedCompleted };
  }
  const body = { simulateFailure: simulateFailure, adaptation: adaptation };
  const res = await fetchAgentWithFallback("/api/agent/replan", body);
  if (!res.ok) return;
  const r = res.data;
  els.planResult.classList.add("hidden");
  els.replanResult.classList.remove("hidden");
  modeBadge(els.replanModeBadge, r.mode);
  els.replanFallbackReason.textContent = r.fallbackReason || "";
  els.replanFallbackReason.style.display = r.fallbackReason ? "block" : "none";
  lastAIMode = r.mode;
  renderSummary();
  els.replanSummary.textContent = r.summary || "";
  els.replanImpact.textContent = r.impact || "";
  els.replanNextFocus.textContent = r.nextFocus || "";
  scrollResultIntoView(els.replanResult);
}

// Mark plan outdated when profile/goal/path changes.
function checkPlanOutdated() {
  if (!planFingerprint) return;
  fetchJSON("/api/agent/status", "GET").then((res) => {
    if (!res.ok) return;
    const st = res.data;
    if (st.fingerprint && st.fingerprint !== planFingerprint) {
      els.planOutdated.classList.remove("hidden");
    } else {
      els.planOutdated.classList.add("hidden");
    }
  }).catch(() => {});
}

// ===== Sidebar summary (reactive @jsweb/ui scope) =====

function renderSummary() {
  const hasGoal = profile.goal != null;
  summary.goalText = hasGoal
    ? (profile.goal.description || "") + " (" + profile.goal.type + ")"
    : "No goal set";
  const targets = profile.goal ? profile.goal.targetSkills : [];
  let matched = 0;
  for (const id of targets) {
    const sk = profile.skills.find((p) => p.skillId === id);
    if ((sk && sk.level !== "Beginner") || isStepCompleted(id)) matched++;
  }
  const total = targets.length;
  const readiness = total === 0 ? 0 : Math.round(matched / total * 100);
  summary.readinessText = readiness + "% ready";
  summary.readinessValue = readiness;
  summary.gapText = gap.effective.length + " missing";
  let completed = 0, totalSteps = 0, pct = 0;
  if (path) {
    completed = path.completedCount || 0;
    totalSteps = path.totalCount || 0;
    pct = path.percent || 0;
  }
  summary.progressText = completed + " / " + totalSteps + " steps";
  summary.progressValue = pct;

  summary.aiText = agentConfig.configured
    ? "Configured: " + (agentConfig.provider || "") + " (" + (agentConfig.model || "") + ")"
    : "Not configured";
  if (lastAIMode) {
    summary.aiText += " · " + (lastAIMode === "ai" ? "AI-Enhanced" : "Deterministic Fallback");
  }
  // The sidebar summary is driven entirely by @jsweb/ui :text/:style directives
  // bound to this reactive scope. No direct DOM writes here.
}

function initSummaryScope() {
  if (summaryScope) return;
  if (!(window.jsweb && window.jsweb.ui)) return;
  const { reactive, createScope } = window.jsweb.ui;
  const reactiveSummary = reactive({
    goalText: summary.goalText,
    readinessText: summary.readinessText,
    readinessValue: summary.readinessValue,
    gapText: summary.gapText,
    progressText: summary.progressText,
    progressValue: summary.progressValue,
    aiText: summary.aiText,
    openAISettings: summary.openAISettings,
  });
  summaryScope = createScope("#sidebar-summary", reactiveSummary);
  const _render = renderSummary;
  renderSummary = function () {
    _render();
    reactiveSummary.goalText = summary.goalText;
    reactiveSummary.readinessText = summary.readinessText;
    reactiveSummary.readinessValue = summary.readinessValue;
    reactiveSummary.gapText = summary.gapText;
    reactiveSummary.progressText = summary.progressText;
    reactiveSummary.progressValue = summary.progressValue;
    reactiveSummary.aiText = summary.aiText;
  };
}

window.__initSummary = function () {
  initSummaryScope();
  renderSummary();
};

// Load hook for the async @jsweb/ui CDN script, registered from JS (no inline
// onload attribute) so a strict CSP without 'unsafe-inline' for scripts works.
// Handles both load orders:
//   1. Script already executed when app.js runs → window.jsweb.ui exists,
//      initialize immediately.
//   2. Script still loading → attach load listener, initialize on load.
// If the script never loads (network failure, DNS, CDN outage, SRI failure),
// show a persistent toast explaining the problem; nothing throws and the rest
// of the page keeps working.
const jswebUiScript = document.getElementById("jsweb-ui-script");
let libraryLoadTimer = null;
let libraryErrorShown = false;

function showLibraryLoadError() {
  if (libraryErrorShown) return;
  libraryErrorShown = true;
  showFeedback("error", "Connection error: could not load the required interface libraries. Check your internet connection and refresh the page.", true);
}

function initJswebUi() {
  if (window.__jswebUiLoaded) return;
  window.__jswebUiLoaded = true;
  if (typeof window.__initSummary === "function") window.__initSummary();
}

function handleJswebUiLoad() {
  if (libraryLoadTimer) {
    clearTimeout(libraryLoadTimer);
    libraryLoadTimer = null;
  }
  // Slow but successful load: clear a stale library-error toast so the user
  // isn't left with a false positive.
  if (els.feedback.textContent.includes("required interface libraries")) {
    clearFeedback();
    libraryErrorShown = false;
  }
  initJswebUi();
}

if (jswebUiScript) {
  if (window.jsweb && window.jsweb.ui) {
    initJswebUi();
  } else {
    jswebUiScript.addEventListener("load", handleJswebUiLoad);
    jswebUiScript.addEventListener("error", () => {
      if (libraryLoadTimer) {
        clearTimeout(libraryLoadTimer);
        libraryLoadTimer = null;
      }
      showLibraryLoadError();
    });
    // Fallback: the script may have failed before this listener was
    // registered. If the library is still unavailable after 6s, report it.
    libraryLoadTimer = setTimeout(() => {
      libraryLoadTimer = null;
      if (!(window.jsweb && window.jsweb.ui)) {
        showLibraryLoadError();
      }
    }, 6000);
  }
}

// ===== withBusy helper =====

function withBusy(button, label, fn) {
  return async function (ev) {
    if (button.getAttribute("aria-busy") === "true") return;
    const origHTML = button.innerHTML;
    button.setAttribute("aria-busy", "true");
    button.disabled = true;
    button.textContent = label;
    try {
      return await fn(ev);
    } finally {
      button.disabled = false;
      button.removeAttribute("aria-busy");
      button.innerHTML = origHTML;
    }
  };
}
// ===== Step controller =====

const steps = [
  { id: "step-1", panel: "panel-1" },
  { id: "step-2", panel: "panel-2" },
  { id: "step-3", panel: "panel-3" },
  { id: "step-4", panel: "panel-4" },
];
let activeStepIndex = 0;

function getStepEl(i) { return document.getElementById(steps[i].id); }
function getPanelEl(i) { return document.getElementById(steps[i].panel); }

function switchStep(index) {
  if (index < 0 || index >= steps.length || index === activeStepIndex) return;
  const prev = getStepEl(activeStepIndex);
  const nextEl = getStepEl(index);
  prev.removeAttribute("aria-current");
  prev.setAttribute("tabindex", "-1");
  getPanelEl(activeStepIndex).classList.add("hidden");
  nextEl.setAttribute("aria-current", "step");
  nextEl.setAttribute("tabindex", "0");
  getPanelEl(index).classList.remove("hidden");
  nextEl.focus({ preventScroll: true });
  activeStepIndex = index;
  updateCanvasTitle();
  renderActivity();
  window.scrollTo({ top: 0, behavior: "auto" });
}

const canvasTitles = [
  { title: "Profile & Goal", sub: "Shape the starting point for your learning path." },
  { title: "Gap Analysis", sub: "Skills missing to reach your goal." },
  { title: "Learning Path", sub: "Ordered steps, progress, and what comes next." },
  { title: "AI Coach", sub: "Plan and fallback" },
];

function updateCanvasTitle() {
  const c = canvasTitles[activeStepIndex];
  if (!c) return;
  if (els.canvasTitle) els.canvasTitle.textContent = c.title;
  if (els.canvasSub) els.canvasSub.textContent = c.sub;
  if (els.pathChip) {
    const show = activeStepIndex === 2 && els.pathChip.textContent.trim() !== "";
    els.pathChip.classList.toggle("hidden", !show);
  }
}

function initSteps() {
  const rail = document.querySelector('.step-rail');
  if (!rail) return;

  rail.addEventListener("click", (ev) => {
    const btn = ev.target.closest('button.step');
    if (!btn) return;
    const idx = steps.findIndex((s) => s.id === btn.id);
    if (idx !== -1) switchStep(idx);
  });

  rail.addEventListener("keydown", (ev) => {
    const btn = ev.target.closest('button.step');
    if (!btn) return;
    const idx = steps.findIndex((s) => s.id === btn.id);
    let next = idx;
    switch (ev.key) {
      case "ArrowRight":
      case "ArrowDown": next = (idx + 1) % steps.length; ev.preventDefault(); break;
      case "ArrowLeft":
      case "ArrowUp": next = (idx - 1 + steps.length) % steps.length; ev.preventDefault(); break;
      case "Home": next = 0; ev.preventDefault(); break;
      case "End": next = steps.length - 1; ev.preventDefault(); break;
      default: return;
    }
    switchStep(next);
  });
}

// ===== Taxonomy combobox =====

function filterTaxonomySkills(query, excludedSet) {
  const q = (query || "").trim().toLowerCase();
  const exact = [];
  const prefix = [];
  const nameHit = [];
  const pathHit = [];
  for (const s of taxonomy) {
    if (excludedSet && excludedSet.has(s.id)) continue;
    const name = s.name.toLowerCase();
    const path = pathLabel(s.id).toLowerCase();
    if (!q) {
      nameHit.push(s);
    } else if (name === q) {
      exact.push(s);
    } else if (name.startsWith(q)) {
      prefix.push(s);
    } else if (name.includes(q)) {
      nameHit.push(s);
    } else if (path.includes(q)) {
      pathHit.push(s);
    }
  }
  return [...exact, ...prefix, ...nameHit, ...pathHit];
}

function findTaxonomyMatch(query, excludedSet) {
  const q = (query || "").trim().toLowerCase();
  if (!q) return null;
  const exact = taxonomy.find((s) => s.name.toLowerCase() === q);
  if (exact) return exact;
  const filtered = filterTaxonomySkills(q, excludedSet);
  if (filtered.length > 0) return filtered[0];
  const anyMatch = filterTaxonomySkills(q, null);
  return anyMatch.length > 0 ? anyMatch[0] : null;
}

function attachSkillCombobox(inputEl, { excludeIds, onSelect }) {
  if (!inputEl) return;
  const wrap = inputEl.closest(".input-icon-wrap") || inputEl.parentElement;
  if (!wrap) return;

  const menuId = (inputEl.id || "skill-combobox") + "-listbox";
  const menu = document.createElement("ul");
  menu.id = menuId;
  menu.className = "combobox-menu hidden";
  menu.setAttribute("role", "listbox");
  menu.setAttribute("aria-label", inputEl.getAttribute("aria-label") || "Skill suggestions");
  wrap.appendChild(menu);

  inputEl.setAttribute("role", "combobox");
  inputEl.setAttribute("aria-autocomplete", "list");
  inputEl.setAttribute("aria-expanded", "false");
  inputEl.setAttribute("aria-controls", menuId);
  inputEl.setAttribute("autocomplete", "off");

  let open = false;
  let matches = [];
  let activeIndex = -1;

  function updateActiveDescendant() {
    const options = menu.querySelectorAll('[role="option"]');
    options.forEach((opt, i) => {
      const active = i === activeIndex;
      opt.classList.toggle("active", active);
      opt.setAttribute("aria-selected", String(active));
      if (active) {
        inputEl.setAttribute("aria-activedescendant", opt.id);
        opt.scrollIntoView({ block: "nearest" });
      }
    });
    if (activeIndex < 0 || activeIndex >= options.length) {
      inputEl.removeAttribute("aria-activedescendant");
    }
  }

  function close() {
    open = false;
    activeIndex = -1;
    menu.classList.add("hidden");
    inputEl.setAttribute("aria-expanded", "false");
    inputEl.removeAttribute("aria-activedescendant");
  }

  function selectSkill(skill) {
    inputEl.value = "";
    close();
    clearErrorFeedback();
    onSelect(skill);
  }

  function render(highlightFirst) {
    const excluded = new Set(excludeIds ? excludeIds() : []);
    const q = inputEl.value.trim();
    matches = filterTaxonomySkills(q, excluded).slice(0, 12);
    menu.innerHTML = "";
    activeIndex = matches.length > 0 && highlightFirst ? 0 : -1;

    if (matches.length === 0) {
      const empty = document.createElement("li");
      empty.className = "combobox-empty";
      empty.textContent = "No matching skills in taxonomy";
      menu.appendChild(empty);
    } else {
      matches.forEach((s, idx) => {
        const li = document.createElement("li");
        li.id = menuId + "-opt-" + idx;
        li.className = "combobox-option" + (idx === activeIndex ? " active" : "");
        li.setAttribute("role", "option");
        li.setAttribute("aria-selected", String(idx === activeIndex));

        const nameEl = document.createElement("span");
        nameEl.className = "combobox-option-name";
        nameEl.textContent = s.name;
        li.appendChild(nameEl);

        const pathEl = document.createElement("span");
        pathEl.className = "combobox-option-path";
        pathEl.textContent = pathLabel(s.id);
        li.appendChild(pathEl);

        li.addEventListener("click", (e) => {
          e.preventDefault();
          selectSkill(s);
        });
        menu.appendChild(li);
      });
    }

    open = true;
    menu.classList.remove("hidden");
    inputEl.setAttribute("aria-expanded", "true");
    updateActiveDescendant();
  }

  menu.addEventListener("mousedown", (e) => {
    // Keep focus on input so blur does not dismiss the menu before click fires.
    e.preventDefault();
  });

  inputEl.addEventListener("focus", () => {
    render(inputEl.value.trim() !== "");
  });

  inputEl.addEventListener("click", () => {
    if (!open) render(inputEl.value.trim() !== "");
  });

  inputEl.addEventListener("input", () => {
    clearErrorFeedback();
    render(inputEl.value.trim() !== "");
  });

  inputEl.addEventListener("blur", (e) => {
    if (e.relatedTarget && wrap.contains(e.relatedTarget)) return;
    close();
  });

  inputEl.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (!open) {
        render(true);
      } else if (matches.length > 0) {
        activeIndex = (activeIndex + 1) % matches.length;
        updateActiveDescendant();
      }
      return;
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      if (!open) {
        render(true);
      } else if (matches.length > 0) {
        activeIndex = activeIndex <= 0 ? matches.length - 1 : activeIndex - 1;
        updateActiveDescendant();
      }
      return;
    }
    if (e.key === "Escape") {
      if (open) {
        e.preventDefault();
        close();
      }
      return;
    }
    if (e.key === "Enter") {
      e.preventDefault();
      const q = inputEl.value.trim();
      if (!open) {
        render(q !== "");
      }
      if (matches.length > 0 && (activeIndex >= 0 || q !== "")) {
        const chosen = matches[activeIndex >= 0 ? activeIndex : 0];
        selectSkill(chosen);
      }
    }
  });

  document.addEventListener("click", (e) => {
    if (open && !wrap.contains(e.target)) {
      close();
    }
  });
}

// ===== event wiring ====

function wireEvents() {
  els.taxSearch.addEventListener("input", renderTaxonomy);
  els.taxBrowseAll.addEventListener("click", () => {
    const browse = document.getElementById("tax-browse");
    if (!browse) return;
    const isHidden = browse.classList.toggle("hidden");
    els.taxBrowseAll.setAttribute("aria-expanded", String(!isHidden));
    if (!isHidden) {
      els.taxSearch.value = "";
      els.taxSearch.dispatchEvent(new Event("input", { bubbles: true }));
      els.taxSearch.focus();
    }
  });

  attachSkillCombobox(els.addSkillSearch, {
    excludeIds: () => profile.skills.map((sk) => sk.skillId),
    onSelect: (s) => withBusy(els.addSkillBtn, "Adding…", () => addProfileSkill(s.id))(),
  });

  function addSkillFromInput() {
    const raw = els.addSkillSearch.value.trim();
    if (!raw) return;
    const excluded = new Set(profile.skills.map((sk) => sk.skillId));
    const match = findTaxonomyMatch(raw, excluded);
    if (!match) { showFeedback("error", "Unknown skill: " + els.addSkillSearch.value); return; }
    if (excluded.has(match.id)) {
      showFeedback("error", match.name + " is already in your profile");
      return;
    }
    els.addSkillSearch.value = "";
    return withBusy(els.addSkillBtn, "Adding…", () => addProfileSkill(match.id))();
  }
  els.addSkillBtn.addEventListener("click", addSkillFromInput);

  attachSkillCombobox(els.goalTargetSearch, {
    excludeIds: () => goalTargets,
    onSelect: (s) => {
      if (!goalTargets.includes(s.id)) goalTargets.push(s.id);
      renderGoalTargets();
    },
  });

  els.goalTargetAdd.addEventListener("click", () => {
    const raw = els.goalTargetSearch.value.trim();
    if (!raw) return;
    const excluded = new Set(goalTargets);
    const match = findTaxonomyMatch(raw, excluded);
    if (!match) { showFeedback("error", "Unknown skill: " + els.goalTargetSearch.value); return; }
    if (excluded.has(match.id)) {
      showFeedback("error", match.name + " is already a target");
      return;
    }
    goalTargets.push(match.id);
    els.goalTargetSearch.value = "";
    renderGoalTargets();
  });

  els.goalTypeRole.addEventListener("click", () => { setGoalType("role"); });
  els.goalTypeProject.addEventListener("click", () => { setGoalType("project"); });
  els.goalTypeNewStack.addEventListener("click", () => { setGoalType("new_stack"); });

  function setGoalType(type) {
    if (profile.goal) profile.goal.type = type;
    els.goalType.value = type;
    updateSegmented(type);
  }

  els.goalDescription.addEventListener("input", () => { if (profile.goal) profile.goal.description = els.goalDescription.value; });

  const goalSaveBtn = document.getElementById("goal-save-btn");
  if (goalSaveBtn) {
    goalSaveBtn.addEventListener("click", async (e) => {
      e.preventDefault();
      const ok = await doSaveProfile(goalSaveBtn);
      if (ok) switchStep(1); // Gap Analysis
    });
  }

  attachSkillCombobox(els.gapAddSearch, {
    excludeIds: () => [...profile.skills.map((sk) => sk.skillId), ...gap.effective.map((s) => s.id)],
    onSelect: (s) => withBusy(els.gapAddBtn, "Adding…", () => addToGap(s.id))(),
  });

  els.gapAddBtn.addEventListener("click", () => {
    const raw = els.gapAddSearch.value.trim();
    if (!raw) return;
    const profileIds = new Set(profile.skills.map((sk) => sk.skillId));
    const effectiveIds = new Set(gap.effective.map((s) => s.id));
    const excluded = new Set([...profileIds, ...effectiveIds]);
    const match = findTaxonomyMatch(raw, excluded);
    if (!match) { showFeedback("error", "Unknown skill: " + els.gapAddSearch.value); return; }
    if (profileIds.has(match.id)) {
      showFeedback("error", match.name + " is already in your profile");
      els.gapAddSearch.value = "";
      return;
    }
    if (effectiveIds.has(match.id)) {
      showFeedback("error", match.name + " is already in the gap");
      els.gapAddSearch.value = "";
      return;
    }
    els.gapAddSearch.value = "";
    return withBusy(els.gapAddBtn, "Adding…", () => addToGap(match.id))();
  });

  // Filter chips
  els.gapFilterAll.addEventListener("click", () => { setGapFilter("all"); });
  els.gapFilterMissing.addEventListener("click", () => { setGapFilter("missing"); });
  els.gapFilterMatched.addEventListener("click", () => { setGapFilter("matched"); });

  function setGapFilter(f) {
    document.querySelectorAll('#gap-filter-all, #gap-filter-missing, #gap-filter-matched').forEach((b) => b.classList.remove("on"));
    document.getElementById('gap-filter-' + f).classList.add("on");
    renderGapMatrix();
  }

  // Gap back / next
  document.getElementById("gap-back-btn").addEventListener("click", () => { switchStep(0); });
  document.getElementById("gap-next-btn").addEventListener("click", () => { switchStep(2); });

  // ===== AI agent wiring =====
  els.agentProvider.addEventListener("change", () => { updateProviderDefaults(els.agentProvider.value); });
  els.agentRicherBtn.addEventListener("click", () => {
    const meta = agentConfig.providers.find((p) => p.id === els.agentProvider.value);
    const richer = meta ? meta.richerModel : "";
    if (richer) els.agentModel.value = richer;
  });
  const agentForm = document.getElementById("agent-config-form");
  if (agentForm) {
    agentForm.addEventListener("submit", (ev) => {
      ev.preventDefault();
      withBusy(els.agentSaveBtn, "Saving…", saveAgentConfig)(ev);
    });
  }
  els.agentClearBtn.addEventListener("click", withBusy(els.agentClearBtn, "Clearing…", clearAgentConfig));
  els.agentSimulate.addEventListener("change", () => { simulateFailure = els.agentSimulate.checked; });
  els.agentGeneratePlan.addEventListener("click", withBusy(els.agentGeneratePlan, "Generating…", generatePlan));
  els.planRetry.addEventListener("click", withBusy(els.planRetry, "Retrying…", generatePlan));
  els.goalTargetAddSuggest.addEventListener("click", withBusy(els.goalTargetAddSuggest, "Suggesting…", suggestSkills));
  els.suggestRetry.addEventListener("click", withBusy(els.suggestRetry, "Retrying…", suggestSkills));
  els.suggestDismissAll.addEventListener("click", () => {
    els.suggestList.innerHTML = "";
    els.agentSuggestions.classList.add("hidden");
  });
  els.agentExplainAdaptation.addEventListener("click", withBusy(els.agentExplainAdaptation, "Explaining…", explainAdaptation));
  els.replanRetry.addEventListener("click", withBusy(els.replanRetry, "Retrying…", explainAdaptation));

  // Study plan export
  els.exportDownloadBtn.addEventListener("click", withBusy(els.exportDownloadBtn, "Preparing…", downloadStudyPlan));
  els.exportCopyBtn.addEventListener("click", withBusy(els.exportCopyBtn, "Copying…", copyStudyPlan));

  // Step controller + summary AI-settings shortcut
  initSteps();
  const aiSettingsBtn = document.getElementById("sidebar-ai-settings");
  if (aiSettingsBtn) {
    aiSettingsBtn.addEventListener("click", () => { summary.openAISettings(); });
  }
}

// Wire up all event listeners (steps, forms, AI actions) and load state.
wireEvents();
loadState().catch((err) => {
  showFeedback("error", "Startup failed: " + (err.message || err));
});
