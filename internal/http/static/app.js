const BASE = "";
const taxonomy = [];      // list of {id, name, parentId, category}
const byId = {};          // id -> skill
const profile = { skills: [], goal: null, gapOverrides: { added: [], removed: [] } };
const gap = { automatic: [], added: [], removed: [], effective: [] };
let goalTargets = [];   // local target skill ids being edited
let path = null;        // current PathView from /api/path
let previousPath = null;// snapshot before a profile/gap mutation (adaptation banner)
let agentConfig = { configured: false, provider: "", model: "", baseUrl: "" };
let planFingerprint = null;      // fingerprint of the last generated AI plan
let simulateFailure = false;     // failure toggle (not persisted)
let lastAIMode = null;           // last AI result mode: "ai" | "fallback" | null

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
  taxSearch: document.getElementById("tax-search"),
  taxList: document.getElementById("tax-list"),
  taxBrowseAll: document.getElementById("tax-browse-all"),
  taxBrowseHint: document.getElementById("tax-browse-hint"),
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
  removedList: document.getElementById("removed-list"),
  pathState: document.getElementById("path-state"),
  adaptationBanner: document.getElementById("adaptation-banner"),
  pathChip: document.getElementById("path-chip"),
  phases: document.getElementById("phases"),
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

function showFeedback(kind, message) {
  const fb = els.feedback;
  fb.textContent = message;
  fb.className = "toast " + kind;
  if (kind === "error") {
    fb.setAttribute("role", "alert");
    fb.setAttribute("aria-live", "assertive");
  } else if (kind === "success") {
    fb.setAttribute("role", "status");
    fb.setAttribute("aria-live", "polite");
  }
  fb.setAttribute("aria-hidden", message ? "false" : "true");
  if (message && kind === "success") {
    setTimeout(() => { showFeedback("", ""); }, 4000);
  }
}

async function fetchJSON(path, method, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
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
  }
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
    btn.onclick = () => withBusy(btn, "Adding…", () => addProfileSkill(s.id))();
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
  if (els.taxBrowseHint) els.taxBrowseHint.style.display = shown ? "none" : "block";
}

function addProfileSkill(id) {
  if (profile.skills.some((sk) => sk.skillId === id)) return;
  profile.skills.push({ skillId: id, level: "Beginner", years: 0, note: "" });
  saveProfile();
}

function skillStatusIcon(sk) {
  const lvl = sk.level;
  if (lvl === "Beginner") return { char: "radio_button_checked", cls: "warning" };
  return { char: "check_circle", cls: "success" };
}

function skillLevelPill(sk) {
  const lvl = sk.level;
  let cls = "level-pill";
  if (lvl === "Beginner") cls += " warning";
  else if (lvl === "Intermediate") cls += " partial";
  else cls += " success";
  return '<span class="' + cls + '">' + sk.level + '</span>';
}

function renderProfile() {
  els.profileList.innerHTML = "";
  if (profile.skills.length === 0) {
    els.emptyProfile.style.display = "block";
  } else {
    els.emptyProfile.style.display = "none";
  }
  for (const sk of profile.skills) {
    const s = byId[sk.skillId];
    if (!s) continue;
    const st = skillStatusIcon(sk);
    const row = document.createElement("div");
    row.className = "profile-row";

    const line1 = document.createElement("div");
    line1.className = "profile-line profile-line-1";
    const icon = document.createElement("span");
    icon.className = "status-icon " + st.cls;
    icon.textContent = st.char;
    line1.appendChild(icon);
    const name = document.createElement("span");
    name.className = "name";
    name.textContent = s.name;
    line1.appendChild(name);
    const pill = document.createElement("span");
    pill.innerHTML = skillLevelPill(sk);
    line1.appendChild(pill);
    const btnRem = document.createElement("button");
    btnRem.type = "button";
    btnRem.textContent = "×";
    btnRem.className = "remove-btn ghost";
    btnRem.setAttribute("aria-label", "Remove " + s.name + " from profile");
    btnRem.onclick = () => {
      profile.skills = profile.skills.filter((x) => x.skillId !== sk.skillId);
      saveProfile();
    };
    line1.appendChild(btnRem);
    row.appendChild(line1);

    const line2 = document.createElement("div");
    line2.className = "profile-line profile-line-2";
    const sel = document.createElement("select");
    sel.setAttribute("aria-label", "Level for " + s.name);
    for (const lvl of ["Beginner", "Intermediate", "Advanced"]) {
      const o = document.createElement("option");
      o.value = lvl;
      o.textContent = lvl;
      if (o.value === sk.level) o.selected = true;
      sel.appendChild(o);
    }
    sel.onchange = () => { sk.level = sel.value; saveProfile(); };
    line2.appendChild(sel);
    const inYears = document.createElement("input");
    inYears.type = "number";
    inYears.min = "0";
    inYears.value = sk.years;
    inYears.setAttribute("aria-label", "Years for " + s.name);
    inYears.onchange = () => { sk.years = Math.max(0, parseInt(inYears.value, 10) || 0); saveProfile(); };
    line2.appendChild(inYears);
    const inNote = document.createElement("input");
    inNote.type = "text";
    inNote.value = sk.note;
    inNote.setAttribute("aria-label", "Note for " + s.name);
    inNote.onchange = () => { sk.note = inNote.value; saveProfile(); };
    line2.appendChild(inNote);
    row.appendChild(line2);

    els.profileList.appendChild(row);
  }
}

function renderGoalTargets() {
  els.goalTargets.innerHTML = "";
  for (const id of goalTargets) {
    const chip = document.createElement("span");
    chip.className = "chip";
    chip.textContent = pathLabel(id) + " ";
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = "×";
    b.className = "chip-remove ghost";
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
    els.gapEmpty.style.display = "block";
    renderSummary();
    return;
  }
  els.gapEmpty.style.display = "none";
  els.gapPanel.classList.remove("hidden");
  renderGapMatrix();
  renderGapControls();
  renderSummary();
}

function renderGapMatrix() {
  const eff = gap.effective;
  const total = gap.targets ? gap.targets.length : eff.length;
  let matched = 0, partial = 0, missing = 0;
  for (const s of eff) {
    const sk = profile.skills.find((p) => p.skillId === s.id);
    if (!sk) { missing++; continue; }
    if (sk.level === "Beginner") partial++;
    else matched++;
  }
  const readiness = total === 0 ? 0 : Math.round(matched / total * 100);
  const hours = estimateHours(eff);
  const weeks = Math.ceil(hours / 4);

  els.gapReadiness.textContent = readiness + "% ready";
  els.gapMissing.textContent = missing;
  els.gapMissingDetail.textContent = matched + " core · " + partial + " partial";
  els.gapEffort.textContent = hours + "h";
  els.gapEffortDetail.textContent = "~" + weeks + " weeks at 4h/wk";

  // Filter chips counts
  els.gapFilterAll.textContent = "All (" + eff.length + ")";
  els.gapFilterMissing.textContent = "Missing (" + missing + ")";
  els.gapFilterMatched.textContent = "Matched (" + matched + ")";

  els.matrixBody.innerHTML = "";
  const activeFilter = document.querySelector('#gap-filter-all.on') ? 'all' :
                 document.querySelector('#gap-filter-missing.on') ? 'missing' : 'matched';
  for (const s of eff) {
    const sk = profile.skills.find((p) => p.skillId === s.id);
    const isMissing = !sk;
    const isPartial = sk && sk.level === "Beginner";
    const isMatched = sk && sk.level !== "Beginner";
    let show = true;
    if (activeFilter === 'missing') show = isMissing;
    else if (activeFilter === 'matched') show = isMatched;
    else if (activeFilter === 'partial') show = isPartial;
    // 'all' shows everything
    if (!show) continue;
    const status = !sk ? "missing" : (sk.level === "Beginner" ? "partial" : "matched");
    const row = document.createElement("tr");
    row.innerHTML =
      '<td><span class="matrix-icon ' + status + '"></span><span class="matrix-name">' + s.name + '</span></td>' +
      '<td><span class="matrix-current">' + (sk ? sk.level : "—") + ' &rarr; <span class="matrix-target">Intermediate</span></span></td>' +
      '<td><span class="status-pill ' + status + '">' + (status.charAt(0).toUpperCase() + status.slice(1)) + '</span></td>' +
      '<td><button class="btn destructive" style="padding:4px 8px;font-size:11px;" aria-label="Remove ' + s.name + ' from gap">Remove</button></td>';
    row.querySelector('button').onclick = () => withBusy(row.querySelector('button'), "Removing…", () => removeFromGap(s.id))();
    els.matrixBody.appendChild(row);
  }
}

function renderGapControls() {
  els.removedList.innerHTML = "";
  for (const s of gap.removed) {
    const li = document.createElement("li");
    li.textContent = pathLabel(s.id) + " (removed)";
    const restore = document.createElement("button");
    restore.type = "button";
    restore.textContent = "Restore";
    restore.className = "secondary";
    restore.setAttribute("aria-label", "Restore " + pathLabel(s.id) + " to the gap");
    restore.onclick = () => withBusy(restore, "Restoring…", () => restoreRemoved(s.id))();
    li.appendChild(restore);
    els.removedList.appendChild(li);
  }
}

function estimateHours(steps) {
  let total = 0;
  for (const s of steps) {
    const sk = profile.skills.find((p) => p.skillId === s.id);
    const isTarget = s.role === "target";
    if (s.role === "prerequisite" || s.role === "manual") total += 4;
    else if (isTarget) total += 5;
    else total += 3;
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
}

function renderPath() {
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
    els.pathChip.textContent = path.completedCount + " of " + path.totalCount + " steps · " + path.percent + "% ready";
    renderPathPhases();
  } else {
    els.pathChip.textContent = "";
    els.phases.innerHTML = "";
  }
  renderSummary();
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
    const weeksStart = Math.ceil((cumHours - hours) / 4);
    const weeksEnd = Math.ceil(cumHours / 4);
    const phaseEl = document.createElement("div");
    phaseEl.className = "phase";
    phaseEl.innerHTML =
      '<div class="phase-head"><span class="phase-title">Phase ' + phaseNum + ' · ' + root + '</span><span class="phase-weeks">Weeks ' + (weeksStart + 1) + '–' + weeksEnd + ' (est.)</span></div>' +
      '<ul class="phase-steps"></ul>';
    const listEl = phaseEl.querySelector(".phase-steps");
    for (const s of phaseSteps) {
      const sk = profile.skills.find((p) => p.skillId === s.id);
      const completed = s.completed || false;
      const li = document.createElement("li");
      li.className = "path-step" + (completed ? " completed" : "") + (path.nextStepId == s.skill.id ? " next" : "");
      const circle = document.createElement("span");
      circle.className = "completion-circle " + (completed ? "done" : "");
      circle.textContent = completed ? "✓" : "";
      circle.onclick = () => updateStep(s.skill.id, !completed, s.note || "");
      li.appendChild(circle);
      const label = document.createElement("span");
      label.className = "path-label";
      label.textContent = (s.path && s.path.length) ? s.path.join(" › ") : s.skill.name;
      li.appendChild(label);
      const hours = s.role === "target" ? 5 : (s.role === "prerequisite" || s.role === "manual" ? 4 : 3);
      const meta = document.createElement("span");
      meta.className = "path-meta";
      meta.textContent = hours + "h · " + s.studyFocus;
      if (s.pendingPrerequisites && s.pendingPrerequisites.length > 0) {
        meta.textContent += " · pending: " + s.pendingPrerequisites.map((p) => p.name).join(", ");
      }
      if (s.contextPrerequisites && s.contextPrerequisites.length > 0) {
        meta.textContent += " · outside gap: " + s.contextPrerequisites.map((p) => p.name).join(", ");
      }
      li.appendChild(meta);
      const tag = document.createElement("span");
      tag.className = "path-tag";
      tag.textContent = "#" + pathRoot(s.skill.id);
      li.appendChild(tag);
      if (path.nextStepId == s.skill.id) {
        const nb = document.createElement("span");
        nb.className = "next-badge";
        nb.textContent = "NEXT";
        li.appendChild(nb);
      }
      const startBtn = document.createElement("button");
      startBtn.type = "button";
      startBtn.textContent = "Start module";
      startBtn.className = "start-btn";
      startBtn.onclick = () => startModule(s);
      li.appendChild(startBtn);
      listEl.appendChild(li);

      // Expanded detail (shown when "started")
      const detail = document.createElement("div");
      detail.className = "step-detail";
      detail.innerHTML =
        '<div class="step-detail-inner">' +
        '<label class="detail-label">Note</label>' +
        '<input type="text" class="path-note-input" placeholder="Note…" value="' + (s.note || "") + '">' +
        '<button class="btn secondary mark-complete">' + (completed ? "Mark incomplete" : "Mark complete") + '</button>' +
        '</div>';
      li.appendChild(detail);

      const noteInp = detail.querySelector(".path-note-input");
      noteInp.onchange = (function (id, completed) {
        return () => withBusy(noteInp, "Saving…", () => updateStep(id, completed, noteInp.value))();
      })(s.skill.id, completed);

      const mcBtn = detail.querySelector(".mark-complete");
      mcBtn.onclick = (function (id, completed) {
        return () => withBusy(mcBtn, completed ? "Updating…" : "Completing…", () => updateStep(id, !completed, noteInp.value))();
      })(s.skill.id, completed);
    }
    els.phases.appendChild(phaseEl);
    phaseNum++;
  }
}

function startModule(s) {
  // "Start module" just reveals the expanded detail for the step (no backend call)
  // The detail is already rendered; this could scroll into view or mark as started.
  // We treat it as the user beginning work on the step.
  showFeedback("success", "Started " + s.skill.name);
}
async function updateStep(id, completed, note) {
  const res = await fetchJSON("/api/path/steps/" + id, "PUT", { completed: completed, note: note });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to update step");
    return;
  }
  path = res.data;
  renderPath();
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
  if (!description) { showFeedback("error", "Goal description is required"); return; }
  if (!profile.goal) profile.goal = { type, description, targetSkills: [] };
  profile.goal.type = type;
  profile.goal.description = description;
  profile.goal.targetSkills = goalTargets.slice();
  return withBusy(button, "Saving…", saveProfile)();
}

async function saveProfile() {
  previousPath = path ? JSON.parse(JSON.stringify(path)) : null;
  const goal = profile.goal
    ? {
        type: profile.goal.type,
        description: profile.goal.description,
        targetSkills: goalTargets.slice(),
      }
    : null;
  const res = await fetchJSON("/api/profile", "PUT", { skills: profile.skills, goal });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to save profile");
    return;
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

function renderPlanSteps(steps) {
  els.planSteps.innerHTML = "";
  for (const st of steps) {
    const li = document.createElement("li");
    li.className = "plan-step";
    const name = document.createElement("div");
    name.className = "skill-name";
    name.textContent = st.skill.name + (st.path && st.path.length ? " (" + st.path.join(" › ") + ")" : "");
    li.appendChild(name);
    const sf = document.createElement("p");
    sf.textContent = "Study focus: " + st.studyFocus;
    li.appendChild(sf);
    const ex = document.createElement("p");
    ex.textContent = "Exercise: " + st.exercise;
    li.appendChild(ex);
    const mc = document.createElement("p");
    mc.textContent = "Mastery check: " + st.masteryCheck;
    li.appendChild(mc);
    els.planSteps.appendChild(li);
  }
}

async function generatePlan() {
  const body = { simulateFailure: simulateFailure };
  const res = await fetchJSON("/api/agent/plan", "POST", body);
  if (!res.ok) {
    showFeedback("error", res.code || res.message || "Failed to generate plan");
    return;
  }
  const r = res.data;
  els.planResult.classList.remove("hidden");
  modeBadge(els.planModeBadge, r.mode);
  els.planFallbackReason.textContent = r.fallbackReason || "";
  els.planFallbackReason.style.display = r.fallbackReason ? "inline" : "none";
  planFingerprint = r.fingerprint || null;
  lastAIMode = r.mode;
  renderSummary();
  els.planSummary.textContent = r.summary || "";
  renderPlanSteps(r.steps || []);
  els.planMiniProject.textContent = r.miniProject || "";
  els.planMasteryCheck.textContent = r.masteryCheck || "";
  els.planNextStep.textContent = r.nextStepGuidance || "";
}

async function suggestSkills() {
  const desc = els.goalDescription.value.trim();
  const body = { goalType: els.goalType.value, description: desc, simulateFailure: simulateFailure };
  const res = await fetchJSON("/api/agent/suggest-skills", "POST", body);
  if (!res.ok) {
    showFeedback("error", res.code || res.message || "Failed to suggest skills");
    return;
  }
  const r = res.data;
  els.agentSuggestions.classList.remove("hidden");
  modeBadge(els.suggestModeBadge, r.mode);
  els.suggestFallbackReason.textContent = r.fallbackReason || "";
  els.suggestFallbackReason.style.display = r.fallbackReason ? "inline" : "none";
  lastAIMode = r.mode;
  renderSummary();
  els.suggestList.innerHTML = "";
  for (const s of (r.suggestions || [])) {
    const li = document.createElement("li");
    li.className = "tag";
    li.textContent = (s.path && s.path.length ? s.path.join(" › ") : s.skill.name) + " — " + s.rationale + " ";
    const accept = document.createElement("button");
    accept.type = "button";
    accept.textContent = "Accept";
    accept.className = "secondary";
    accept.onclick = () => {
      if (!goalTargets.includes(s.skill.id)) goalTargets.push(s.skill.id);
      renderGoalTargets();
      li.remove();
    };
    li.appendChild(accept);
    const dismiss = document.createElement("button");
    dismiss.type = "button";
    dismiss.textContent = "Dismiss";
    dismiss.className = "ghost";
    dismiss.onclick = () => li.remove();
    li.appendChild(dismiss);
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
  const res = await fetchJSON("/api/agent/replan", "POST", body);
  if (!res.ok) {
    showFeedback("error", res.code || res.message || "Failed to explain adaptation");
    return;
  }
  const r = res.data;
  els.replanResult.classList.remove("hidden");
  modeBadge(els.replanModeBadge, r.mode);
  els.replanFallbackReason.textContent = r.fallbackReason || "";
  els.replanFallbackReason.style.display = r.fallbackReason ? "inline" : "none";
  lastAIMode = r.mode;
  renderSummary();
  els.replanSummary.textContent = r.summary || "";
  els.replanImpact.textContent = r.impact || "";
  els.replanNextFocus.textContent = r.nextFocus || "";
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
  const effCount = gap.effective ? gap.effective.length : 0;
  const total = gap.targets ? gap.targets.length : effCount;
  let matched = 0;
  for (const s of effCount > 0 ? gap.effective : []) {
    const sk = profile.skills.find((p) => p.skillId === s.id);
    if (sk && sk.level !== "Beginner") matched++;
  }
  const readiness = total === 0 ? 0 : Math.round(matched / total * 100);
  summary.readinessText = readiness + "% ready";
  summary.readinessValue = readiness;
  summary.gapText = effCount + " missing";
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
  // Direct DOM updates so the sidebar summary reflects current state even when
  // the @jsweb/ui CDN scope is unavailable. When the CDN loads,
  // initSummaryScope() also drives the reactive scope.
  const sg = document.getElementById("sidebar-goal");
  if (sg) sg.textContent = summary.goalText;
  const sr = document.getElementById("sidebar-readiness");
  if (sr) sr.textContent = summary.readinessText;
  const sf = document.getElementById("sidebar-progress-fill");
  if (sf) sf.style.width = summary.progressValue + "%";
  const sg2 = document.getElementById("sidebar-gap");
  if (sg2) sg2.textContent = summary.gapText;
  const sp = document.getElementById("sidebar-path");
  if (sp) sp.textContent = summary.progressText;
  const sa = document.getElementById("sidebar-ai");
  if (sa) sa.textContent = summary.aiText;
}

function initSummaryScope() {
  // Double-init guard: the async CDN onload hook may call this after app.js
  // already initialized the scope.
  if (summaryScope) return;
  if (!(window.jsweb && window.jsweb.ui)) return;
  const { reactive, createScope } = window.jsweb.ui;
  // Wrap the plain summary object so property mutations are reflected in the
  // sidebar summary via :text/:style directives.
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
  // Keep the reactive copy in sync with the plain summary on each render.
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

// Exposed for the async CDN <script onload> hook so the summary initializes
// once the CDN is ready, without blocking app.js or the capability panels.
window.__initSummary = function () {
  initSummaryScope();
  renderSummary();
};

// ===== withBusy helper =====

function withBusy(button, label, fn) {
  return async function (ev) {
    if (button.getAttribute("aria-busy") === "true") return;
    const origLabel = button.textContent;
    button.setAttribute("aria-busy", "true");
    button.disabled = true;
    button.textContent = label;
    try {
      return await fn(ev);
    } finally {
      button.disabled = false;
      button.removeAttribute("aria-busy");
      button.textContent = origLabel;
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
// ===== event wiring ====

function wireEvents() {
  els.taxSearch.addEventListener("input", renderTaxonomy);
  els.taxBrowseAll.addEventListener("click", () => {
    els.taxSearch.value = "";
    els.taxSearch.dispatchEvent(new Event("input", { bubbles: true }));
  });

  els.goalTargetAdd.addEventListener("click", () => {
    const q = els.goalTargetSearch.value.trim().toLowerCase();
    for (const s of taxonomy) {
      if (s.name.toLowerCase() === q) {
        if (!goalTargets.includes(s.id)) goalTargets.push(s.id);
        els.goalTargetSearch.value = "";
        renderGoalTargets();
        return;
      }
    }
    showFeedback("error", "Unknown skill: " + els.goalTargetSearch.value);
  });
  els.goalTargetSearch.addEventListener("keypress", (e) => { if (e.key === "Enter") els.goalTargetAdd.click(); });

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
    goalSaveBtn.addEventListener("click", (e) => {
      e.preventDefault();
      return doSaveProfile(goalSaveBtn);
    });
  }

  els.gapAddBtn.addEventListener("click", () => {
    const q = els.gapAddSearch.value.trim().toLowerCase();
    for (const s of taxonomy) {
      if (s.name.toLowerCase() === q) {
        if (profile.skills.some((sk) => sk.skillId === s.id)) {
          showFeedback("error", s.name + " is already in your profile");
        } else {
          return withBusy(els.gapAddBtn, "Adding…", () => addToGap(s.id))();
        }
        els.gapAddSearch.value = "";
        return;
      }
    }
    showFeedback("error", "Unknown skill: " + els.gapAddSearch.value);
  });
  els.gapAddSearch.addEventListener("keypress", (e) => { if (e.key === "Enter") els.gapAddBtn.click(); });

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
  els.agentSaveBtn.addEventListener("click", withBusy(els.agentSaveBtn, "Saving…", saveAgentConfig));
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
