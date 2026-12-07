const BASE = "";
const taxonomy = [];      // list of {id, name, parentId}
const byId = {};          // id -> skill
const profile = { skills: [], goal: null, gapOverrides: { added: [], removed: [] } };
const gap = { automatic: [], added: [], removed: [], effective: [] };
const goalTargets = [];   // local target skill ids being edited

const els = {
  status: document.getElementById("status"),
  feedback: document.getElementById("feedback"),
  taxSearch: document.getElementById("tax-search"),
  taxList: document.getElementById("tax-list"),
  profileTable: document.getElementById("profile-table").querySelector("tbody"),
  emptyProfile: document.getElementById("empty-profile"),
  addSkillSearch: document.getElementById("add-skill-search"),
  addSkillBtn: document.getElementById("add-skill-btn"),
  goalForm: document.getElementById("goal-form"),
  goalType: document.getElementById("goal-type"),
  goalDescription: document.getElementById("goal-description"),
  goalTargetSearch: document.getElementById("goal-target-search"),
  goalTargetAdd: document.getElementById("goal-target-add"),
  goalTargets: document.getElementById("goal-targets"),
  goalTargetsJson: document.getElementById("goal-targets-json"),
  noGoalHint: document.getElementById("no-goal-hint"),
  gapEmpty: document.getElementById("gap-empty"),
  gapPanel: document.getElementById("gap-panel"),
  gapAutoCount: document.getElementById("gap-auto-count"),
  gapEffCount: document.getElementById("gap-eff-count"),
  gapList: document.getElementById("gap-list"),
  gapAddSearch: document.getElementById("gap-add-search"),
  gapAddBtn: document.getElementById("gap-add-btn"),
  removedList: document.getElementById("removed-list"),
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
  fb.className = "feedback " + kind;
  fb.style.display = message ? "block" : "none";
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

function skillOption(id) {
  const s = byId[id];
  if (!s) return "";
  const opt = document.createElement("option");
  opt.value = id;
  opt.textContent = pathLabel(id);
  return opt.outerHTML;
}

function renderTaxonomy() {
  const q = els.taxSearch.value.toLowerCase();
  const list = els.taxList;
  list.innerHTML = "";
  let shown = 0;
  for (const s of taxonomy) {
    if (q && !s.name.toLowerCase().includes(q)) continue;
    const li = document.createElement("li");
    li.textContent = pathLabel(s.id) + "  ";
    const btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = "Add";
    btn.setAttribute("aria-label", "Add " + s.name + " to profile");
    btn.onclick = () => addProfileSkill(s.id);
    li.appendChild(btn);
    list.appendChild(li);
    shown++;
  }
  if (shown === 0) {
    const li = document.createElement("li");
    li.textContent = "No matching skills.";
    li.style.color = "#666";
    list.appendChild(li);
  }
}

function addProfileSkill(id) {
  if (profile.skills.some((sk) => sk.skillId === id)) return;
  profile.skills.push({ skillId: id, level: "Beginner", years: 0, note: "" });
  saveProfile();
}

function renderProfile() {
  const tbody = els.profileTable;
  tbody.innerHTML = "";
  if (profile.skills.length === 0) {
    els.emptyProfile.style.display = "block";
  } else {
    els.emptyProfile.style.display = "none";
  }
  for (const sk of profile.skills) {
    const s = byId[sk.skillId];
    if (!s) continue;
    const tr = document.createElement("tr");
    const tdSkill = document.createElement("td");
    tdSkill.textContent = pathLabel(s.id);
    tr.appendChild(tdSkill);

    const tdLevel = document.createElement("td");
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
    tdLevel.appendChild(sel);
    tr.appendChild(tdLevel);

    const tdYears = document.createElement("td");
    const inYears = document.createElement("input");
    inYears.type = "number";
    inYears.min = "0";
    inYears.value = sk.years;
    inYears.setAttribute("aria-label", "Years for " + s.name);
    inYears.onchange = () => { sk.years = Math.max(0, parseInt(inYears.value, 10) || 0); saveProfile(); };
    tdYears.appendChild(inYears);
    tr.appendChild(tdYears);

    const tdNote = document.createElement("td");
    const inNote = document.createElement("input");
    inNote.type = "text";
    inNote.value = sk.note;
    inNote.setAttribute("aria-label", "Note for " + s.name);
    inNote.onchange = () => { sk.note = inNote.value; saveProfile(); };
    tdNote.appendChild(inNote);
    tr.appendChild(tdNote);

    const tdRem = document.createElement("td");
    const btnRem = document.createElement("button");
    btnRem.type = "button";
    btnRem.textContent = "Remove";
    btnRem.setAttribute("aria-label", "Remove " + s.name + " from profile");
    btnRem.onclick = () => {
      profile.skills = profile.skills.filter((x) => x.skillId !== sk.skillId);
      saveProfile();
    };
    tdRem.appendChild(btnRem);
    tr.appendChild(tdRem);

    tbody.appendChild(tr);
  }

  // add-skill search
  const q = els.addSkillSearch.value.toLowerCase();
  // Rebuild options each render to keep filter live (simple approach).
  els.addSkillBtn.disabled = true;
  els.addSkillBtn.textContent = "Add to profile";
}

function renderGoalTargets() {
  els.goalTargets.innerHTML = "";
  for (const id of goalTargets) {
    const tag = document.createElement("span");
    tag.className = "tag";
    tag.textContent = pathLabel(id) + " ";
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = "×";
    b.onclick = (ev) => { ev.stopPropagation(); goalTargets = goalTargets.filter((x) => x !== id); renderGoalTargets(); };
    tag.appendChild(b);
    els.goalTargets.appendChild(tag);
  }
  els.goalTargetsJson.value = JSON.stringify(goalTargets);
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
  els.goalDescription.value = profile.goal ? profile.goal.description : "";
  renderGoalTargets();
  renderProfile();

  await loadGap();
}

async function loadGap() {
  const res = await fetchJSON("/api/gap", "GET");
  if (!res.ok) {
    if (res.status === 409) {
      els.gapPanel.classList.add("hidden");
      els.gapEmpty.style.display = "block";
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
    b.setAttribute("aria-label", "Remove " + s.name + " from gap");
    b.onclick = () => removeFromGap(s.id);
    li.appendChild(b);
    els.gapList.appendChild(li);
  }

  // removed echo
  els.removedList.innerHTML = "";
  for (const s of gap.removed) {
    const li = document.createElement("li");
    li.textContent = pathLabel(s.id) + " (removed)";
    els.removedList.appendChild(li);
  }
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
  const res = await fetchJSON("/api/gap/overrides", "PUT", { added, removed });
  if (!res.ok) {
    showFeedback("error", res.message || "Failed to save gap overrides");
    return;
  }
  showFeedback("success", "Gap updated");
  profile.gapOverrides.added = res.data.added.map((s) => s.id);
  profile.gapOverrides.removed = res.data.removed.map((s) => s.id);
  await loadGap();
}

async function saveProfile() {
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
}

// ---- event wiring ----
els.taxSearch.addEventListener("input", renderTaxonomy);
els.addSkillSearch.addEventListener("input", () => {
  const hasMatch = taxonomy.some((s) => s.name.toLowerCase().includes(els.addSkillSearch.value.toLowerCase()));
  els.addSkillBtn.disabled = !hasMatch || profile.skills.some((sk) => sk.skillId === skillIdFromSearch());
});
els.addSkillBtn.addEventListener("click", () => {
  const id = skillIdFromSearch();
  if (id != null) addProfileSkill(id);
});

function skillIdFromSearch() {
  const q = els.addSkillSearch.value.trim().toLowerCase();
  for (const s of taxonomy) {
    if (s.name.toLowerCase() === q) return s.id;
  }
  return null;
}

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

els.goalType.addEventListener("change", () => { if (profile.goal) profile.goal.type = els.goalType.value; });
els.goalDescription.addEventListener("input", () => { if (profile.goal) profile.goal.description = els.goalDescription.value; });

els.goalForm.addEventListener("submit", (e) => {
  e.preventDefault();
  const type = els.goalType.value;
  const description = els.goalDescription.value.trim();
  if (!description) { showFeedback("error", "Goal description is required"); return; }
  profile.goal = { type, description, targetSkills: goalTargets.slice() };
  saveProfile();
});

els.gapAddBtn.addEventListener("click", () => {
  const q = els.gapAddSearch.value.trim().toLowerCase();
  for (const s of taxonomy) {
    if (s.name.toLowerCase() === q) {
      if (profile.skills.some((sk) => sk.skillId === s.id)) {
        showFeedback("error", s.name + " is already in your profile");
      } else {
        addToGap(s.id);
      }
      els.gapAddSearch.value = "";
      return;
    }
  }
  showFeedback("error", "Unknown skill: " + els.gapAddSearch.value);
});
els.gapAddSearch.addEventListener("keypress", (e) => { if (e.key === "Enter") els.gapAddBtn.click(); });

loadState().catch((err) => { showFeedback("error", "Startup failed: " + (err.message || err)); });
