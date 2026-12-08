const BASE = "";
const taxonomy = [];      // list of {id, name, parentId}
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

// @jsweb/ui reactive summary strip (CDN, D11).
let summaryScope = null;
const summary = {
  goalText: "No goal set",
  gapText: "0 skills",
  progressText: "0 / 0 (0%)",
  progressValue: 0,
  aiText: "Not configured",
  openAISettings: function () {
    switchStep(3); // AI Coach & Resilience step (1-based)
    const details = document.getElementById("ai-settings-details");
    if (details) details.open = true;
  },
};

const els = {
  feedback: document.getElementById("feedback"),
  taxSearch: document.getElementById("tax-search"),
  taxList: document.getElementById("tax-list"),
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
  gapAutoCount: document.getElementById("gap-auto-count"),
  gapEffCount: document.getElementById("gap-eff-count"),
  gapList: document.getElementById("gap-list"),
  gapAddSearch: document.getElementById("gap-add-search"),
  gapAddBtn: document.getElementById("gap-add-btn"),
  removedList: document.getElementById("removed-list"),
  pathState: document.getElementById("path-state"),
  pathPanel: document.getElementById("path-panel"),
  adaptationBanner: document.getElementById("adaptation-banner"),
  pathSummary: document.getElementById("path-summary"),
  pathCompleted: document.getElementById("path-completed"),
  pathTotal: document.getElementById("path-total"),
  pathPercent: document.getElementById("path-percent"),
  pathList: document.getElementById("path-list"),
  pathNext: document.getElementById("path-next"),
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
}

function addProfileSkill(id) {
  if (profile.skills.some((sk) => sk.skillId === id)) return;
  profile.skills.push({ skillId: id, level: "Beginner", years: 0, note: "" });
  saveProfile();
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
    const row = document.createElement("div");
    row.className = "profile-row";

    // Line 1: skill name + level text + remove.
    const line1 = document.createElement("div");
    line1.className = "profile-line profile-line-1";
    const name = document.createElement("span");
    name.className = "name";
    name.textContent = s.name;
    line1.appendChild(name);
    const levelText = document.createElement("span");
    levelText.className = "level-text";
    levelText.textContent = sk.level + " · " + sk.years + " yrs";
    line1.appendChild(levelText);
    const btnRem = document.createElement("button");
    btnRem.type = "button";
    btnRem.textContent = "×";
    btnRem.className = "ghost";
    btnRem.setAttribute("aria-label", "Remove " + s.name + " from profile");
    btnRem.onclick = () => {
      profile.skills = profile.skills.filter((x) => x.skillId !== sk.skillId);
      saveProfile();
    };
    line1.appendChild(btnRem);
    row.appendChild(line1);

    // Line 2: level select + years + note (note flexible).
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
    b.className = "ghost";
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
  els.gapAutoCount.textContent = "Automatic: " + gap.automatic.length;
  els.gapEffCount.textContent = "Effective: " + gap.effective.length;

  els.gapList.innerHTML = "";
  for (const s of gap.effective) {
    const li = document.createElement("li");
    li.textContent = pathLabel(s.id) + " ";
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = "Remove from gap";
    b.className = "destructive";
    b.setAttribute("aria-label", "Remove " + s.name + " from gap");
    b.onclick = () => withBusy(b, "Removing…", () => removeFromGap(s.id))();
    li.appendChild(b);
    els.gapList.appendChild(li);
  }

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
  renderSummary();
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
  els.pathPanel.style.display = "block";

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
    els.pathSummary.style.display = "block";
    els.pathCompleted.textContent = "Completed: " + path.completedCount;
    els.pathTotal.textContent = "Total: " + path.totalCount;
    els.pathPercent.textContent = "Progress: " + path.percent + "%";
    renderPathSteps();
    els.pathNext.textContent = nextStepLabel();
  } else {
    els.pathSummary.style.display = "none";
    els.pathList.innerHTML = "";
    els.pathNext.textContent = "";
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

function renderPathSteps() {
  els.pathList.innerHTML = "";
  for (const s of path.steps) {
    const li = document.createElement("li");
    li.className = "path-step" +
      (s.completed ? " completed" : "") +
      (path.nextStepId == s.skill.id ? " next" : "");

    const label = document.createElement("div");
    label.className = "path-label";
    label.textContent = (s.path || []).join(" › ");
    li.appendChild(label);

    const meta = document.createElement("div");
    meta.className = "path-meta";
    const badge = document.createElement("span");
    badge.className = "role-badge " + s.role;
    badge.textContent = s.role;
    meta.appendChild(badge);
    const focus = document.createElement("span");
    focus.className = "study-focus";
    focus.textContent = "focus: " + s.studyFocus;
    meta.appendChild(focus);
    if (s.pendingPrerequisites && s.pendingPrerequisites.length > 0) {
      const pend = document.createElement("span");
      pend.className = "pending";
      pend.textContent = "\u26a0 pending: " + s.pendingPrerequisites.map((p) => p.name).join(", ");
      meta.appendChild(pend);
    }
    if (s.contextPrerequisites && s.contextPrerequisites.length > 0) {
      const ctx = document.createElement("span");
      ctx.className = "context";
      ctx.textContent = "outside the active gap: " + s.contextPrerequisites.map((p) => p.name).join(", ");
      meta.appendChild(ctx);
    }
    li.appendChild(meta);

    if (path.nextStepId == s.skill.id) {
      const nb = document.createElement("span");
      nb.className = "next-badge";
      nb.textContent = "NEXT";
      li.appendChild(nb);
    }

    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = s.completed;
    cb.setAttribute("aria-label", "Mark " + s.skill.name + " complete");
    cb.onchange = (function (id, completed, note) {
      return () => withBusy(cb, "Updating…", () => updateStep(id, !completed, note))();
    })(s.skill.id, s.completed, s.note || "");
    li.appendChild(cb);

    const inp = document.createElement("input");
    inp.type = "text";
    inp.className = "path-note-input";
    inp.value = s.note || "";
    inp.placeholder = "Note\u2026";
    inp.onchange = (function (id, completed) {
      return () => withBusy(inp, "Saving…", () => updateStep(id, completed, inp.value))();
    })(s.skill.id, s.completed);
    li.appendChild(inp);

    els.pathList.appendChild(li);
  }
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

// ===== Summary strip =====

function renderSummary() {
  const hasGoal = profile.goal != null;
  summary.goalText = hasGoal
    ? (profile.goal.description || "") + " (" + profile.goal.type + ")"
    : "No goal set";
  const effCount = gap.effective ? gap.effective.length : 0;
  summary.gapText = effCount + " skill" + (effCount === 1 ? "" : "s");

  let completed = 0, total = 0, pct = 0;
  if (path) {
    completed = path.completedCount || 0;
    total = path.totalCount || 0;
    pct = path.percent || 0;
  }
  summary.progressText = completed + " / " + total + " (" + pct + "%)";
  summary.progressValue = pct;

  summary.aiText = agentConfig.configured
    ? "Configured: " + (agentConfig.provider || "") + " (" + (agentConfig.model || "") + ")"
    : "Not configured";
  if (lastAIMode) {
    summary.aiText += " · " + (lastAIMode === "ai" ? "AI-Enhanced" : "Deterministic Fallback");
  }
  // The summary strip is driven entirely by @jsweb/ui :text/:style directives
  // bound to this reactive state. No direct DOM writes here (see D11/B2).
}

function initSummaryScope() {
  // Double-init guard: the async CDN onload hook may call this after app.js
  // already initialized the scope.
  if (summaryScope) return;
  if (!(window.jsweb && window.jsweb.ui)) return;
  const { reactive, createScope } = window.jsweb.ui;
  // Wrap the plain summary object so property mutations are reflected in the
  // sticky header via :text directives.
  const reactiveSummary = reactive({
    goalText: summary.goalText,
    gapText: summary.gapText,
    progressText: summary.progressText,
    progressValue: summary.progressValue,
    aiText: summary.aiText,
    openAISettings: summary.openAISettings,
  });
  summaryScope = createScope("#summary-strip", reactiveSummary);
  // Keep the reactive copy in sync with the plain summary on each render.
  const _render = renderSummary;
  renderSummary = function () {
    _render();
    reactiveSummary.goalText = summary.goalText;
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
  const aiSettingsBtn = document.getElementById("summary-ai-settings");
  if (aiSettingsBtn) {
    aiSettingsBtn.addEventListener("click", () => { summary.openAISettings(); });
  }
}

// Wire up all event listeners (steps, forms, AI actions) and load state.
wireEvents();
loadState().catch((err) => {
    showFeedback("error", "Startup failed: " + (err.message || err));
  });
