/* Crop-Insurance Premium & Claim Assistant: the local interface.
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them. Everything is built with createElement and textContent, so
 * whatever a user typed goes into the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function flash(msg, level) {
    var b = byId("flash");
    b.textContent = msg || "";
    if (level) b.setAttribute("data-level", level); else b.removeAttribute("data-level");
    b.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); window.scrollTo(0, 0); }
  function api(method, path, body) {
    var o = { method: method, headers: {} };
    if (body !== undefined) { o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    return fetch(path, o).then(function (r) {
      return r.json().then(function (p) {
        if (!r.ok) throw new Error((p && p.error) || ("the tool answered " + r.status));
        return p;
      }, function () { throw new Error("the tool answered " + r.status + " with something unreadable"); });
    });
  }
  function formData(form) {
    var out = {};
    Array.prototype.forEach.call(form.elements, function (f) {
      if (!f.name) return;
      out[f.name] = f.type === "checkbox" ? f.checked : f.value;
    });
    return out;
  }
  // "now" is read at the moment it is needed, on the country's own clock.
  function nowIn(country) {
    var parts = {};
    new Intl.DateTimeFormat("en-CA", { timeZone: country === "PH" ? "Asia/Manila" : "Asia/Kolkata", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23" })
      .formatToParts(new Date()).forEach(function (p) { parts[p.type] = p.value; });
    return parts.year + "-" + parts.month + "-" + parts.day + "T" + parts.hour + ":" + parts.minute;
  }
  function zoneLabel(c) { return c === "PH" ? "Philippine time (PHT)" : "India time (IST)"; }

  var state = null;

  /* tabs */
  var tabs = document.querySelectorAll("[data-tab]");
  function showTab(name) {
    Array.prototype.forEach.call(tabs, function (t) {
      var on = t.getAttribute("data-tab") === name;
      t.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + t.getAttribute("data-tab")).hidden = !on;
    });
  }
  Array.prototype.forEach.call(tabs, function (t) {
    t.addEventListener("click", function () { flash(""); showTab(t.getAttribute("data-tab")); });
  });

  /* ---------- premium ---------- */
  var pform = byId("premium-form"), presult = byId("premium-result");
  function showCountryFields() {
    var c = byId("p-country").value;
    Array.prototype.forEach.call(pform.querySelectorAll("[data-country]"), function (d) { d.hidden = d.getAttribute("data-country") !== c; });
  }
  byId("p-country").addEventListener("change", function () {
    // a figure typed for one country never carries over to the other
    ["p-sof", "p-rate", "p-cover"].forEach(function (id) { byId(id).value = ""; });
    showCountryFields();
  });
  // any change makes the shown answer stale, so it goes
  pform.addEventListener("input", function () { presult.hidden = true; });
  pform.addEventListener("change", function () { presult.hidden = true; });
  pform.addEventListener("submit", function (e) {
    e.preventDefault();
    var d = formData(pform), body = { country: d.country, area: d.area, areaUnit: d.areaUnit };
    if (d.country === "IN") { body.season = d.season; body["class"] = d["class"]; body.scaleOfFinance = d.scaleOfFinance; body.notifiedRatePct = d.notifiedRatePct; }
    else { body.crop = d.crop; body.rsbsa = d.rsbsa; body.coverPerHa = d.coverPerHa; }
    api("POST", "/api/premium", body).then(function (r) { flash(""); drawPremium(r); }).catch(fail);
  });
  function stampClass(s) { return s === "ESTIMATE" ? "amber" : "red"; }
  function drawPremium(r) {
    clear(presult);
    var box = el("div", "result-primary");
    box.appendChild(el("span", "stamp " + stampClass(r.stamp), r.stamp));
    if (r.computed) {
      box.appendChild(el("div", "k", r.stamp === "UPPER BOUND" ? "Farmer share: the most it can be" : "Farmer share"));
      box.appendChild(el("div", "v", r.farmerShareText));
      box.appendChild(el("div", "sub", "Sum insured " + r.sumInsuredText + " on " + r.areaHa + " ha · rate " + r.rateUsedPct + "% (" + r.rateBasis + ")"));
    } else {
      box.appendChild(el("div", "k", "No premium figure"));
      box.appendChild(el("p", "reason", r.reason));
      if (r.sumInsuredText) box.appendChild(el("div", "sub", "Amount the area would be insured for: " + r.sumInsuredText + " on " + r.areaHa + " ha"));
    }
    presult.appendChild(box);
    presult.appendChild(el("h3", "sub", "How it was worked out"));
    var ol = el("ol", "steps-list");
    r.steps.forEach(function (s) { ol.appendChild(el("li", null, s)); });
    presult.appendChild(ol);
    if (r.warnings.length) {
      var w = el("div", "note");
      r.warnings.forEach(function (s) { w.appendChild(el("p", null, s)); });
      presult.appendChild(w);
    }
    presult.appendChild(el("h3", "sub", "Rules used"));
    presult.appendChild(rulesList(r.rules));
    var row = el("div", "btnrow");
    var pr = el("button", "btn ghost", "Print this result"); pr.type = "button";
    pr.addEventListener("click", function () { printOnly(presult); });
    row.appendChild(pr);
    presult.appendChild(row);
    presult.hidden = false;
  }
  function basisBadge(b, overridden) {
    if (overridden) return el("span", "basis yours", "your figure");
    return el("span", "basis " + b, b === "official" ? "official source" : "news report");
  }
  function rulesList(rules) {
    var ul = el("ul", "rules-used");
    rules.forEach(function (r) {
      var li = el("li");
      li.appendChild(el("strong", null, r.rule + ": "));
      li.appendChild(document.createTextNode(r.value + " "));
      li.appendChild(basisBadge(r.basis, r.overridden));
      r.source.split(" ; ").forEach(function (u) {
        var a = el("a", "src", "source"); a.href = u; a.rel = "noreferrer"; a.target = "_blank";
        li.appendChild(document.createTextNode(" ")); li.appendChild(a);
      });
      ul.appendChild(li);
    });
    return ul;
  }
  function printOnly(node) {
    node.classList.add("printing");
    document.body.classList.add("print-one");
    window.print();
    document.body.classList.remove("print-one");
    node.classList.remove("printing");
  }

  /* ---------- deadlines ---------- */
  var dform = byId("deadline-form");
  var statusText = { missed: "Missed", "no-date": "No date", urgent: "Urgent", soon: "Soon", open: "Open", enrolled: "Enrolled" };
  var statusColour = { missed: "red", "no-date": "red", urgent: "red", soon: "amber", open: "green", enrolled: "grey" };
  function drawBoard() {
    var counts = byId("board-counts"), board = byId("board");
    clear(counts); clear(board);
    ["missed", "no-date", "urgent", "soon", "open", "enrolled"].forEach(function (k) {
      var c = el("div", "c " + statusColour[k]);
      c.appendChild(el("div", "n", state.counts[k]));
      c.appendChild(el("div", "l", statusText[k]));
      counts.appendChild(c);
    });
    byId("board-empty").hidden = state.board.length > 0;
    counts.hidden = state.board.length === 0;
    state.board.forEach(function (r) {
      var card = el("article", "item " + statusColour[r.status]);
      var head = el("div", "item-head");
      head.appendChild(el("span", "chip " + statusColour[r.status], statusText[r.status]));
      head.appendChild(el("strong", null, r.crop + " · " + r.season));
      card.appendChild(head);
      var dl = el("dl", "kv");
      function kv(k, v) { if (!v) return; dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, v)); }
      kv("Place", r.region + (r.country === "PH" ? " (Philippines)" : " (India)"));
      kv("For", r.forWhom);
      kv("Last day", r.cutoff || "not known");
      kv("Date from", r.source || (r.cutoff ? "not recorded" : ""));
      kv("Notes", r.notes);
      card.appendChild(dl);
      card.appendChild(el("p", "msg", r.message));
      var acts = el("div", "acts");
      var ed = el("button", "small", "Edit"); ed.type = "button";
      ed.setAttribute("aria-label", "Edit " + r.crop + " " + r.season);
      ed.addEventListener("click", function () { editDeadline(r); });
      var del = el("button", "small danger", "Remove"); del.type = "button";
      del.setAttribute("aria-label", "Remove " + r.crop + " " + r.season);
      del.addEventListener("click", function () {
        if (!window.confirm("Remove " + r.crop + ", " + r.season + " from the board?")) return;
        api("DELETE", "/api/deadline?id=" + encodeURIComponent(r.id)).then(function () { flash("Removed.", "ok"); return load(); }).catch(fail);
      });
      acts.appendChild(ed); acts.appendChild(del);
      card.appendChild(acts);
      board.appendChild(card);
    });
  }
  function editDeadline(r) {
    var map = { "d-id": r.id, "d-country": r.country, "d-region": r.region, "d-season": r.season, "d-crop": r.crop, "d-for": r.forWhom, "d-cutoff": r.cutoff, "d-source": r.source, "d-ref": r.enrolledRef, "d-notes": r.notes };
    Object.keys(map).forEach(function (k) { byId(k).value = map[k] || ""; });
    byId("d-enrolled").checked = !!r.enrolled;
    byId("deadline-heading").textContent = "Edit " + r.crop + ", " + r.season;
    byId("d-cancel").hidden = false;
    byId("d-region").focus();
  }
  function resetDeadline() {
    dform.reset(); byId("d-id").value = "";
    byId("deadline-heading").textContent = "Add a crop to the board";
    byId("d-cancel").hidden = true;
  }
  byId("d-cancel").addEventListener("click", resetDeadline);
  dform.addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "/api/deadline", formData(dform)).then(function () { resetDeadline(); flash("Saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- record a loss ---------- */
  var lform = byId("loss-form");
  function causeOptions() {
    var c = byId("l-country").value, sel = byId("l-cause"), was = sel.value;
    clear(sel);
    var ph = el("option", null, "Choose the cause"); ph.value = ""; sel.appendChild(ph);
    state.causes.forEach(function (k) {
      if (k.country !== c) return;
      var o = el("option", null, k.label); o.value = k.key; sel.appendChild(o);
    });
    sel.value = was;
    if (sel.value !== was) sel.value = "";
    byId("l-zone").textContent = zoneLabel(c);
    causeNote();
  }
  function causeNote() {
    var key = byId("l-cause").value, cause = null;
    state.causes.forEach(function (k) { if (k.key === key) cause = k; });
    var note = byId("l-cause-note");
    note.hidden = !(cause && cause.note);
    note.textContent = cause ? cause.note : "";
    byId("l-notified-field").hidden = !(cause && cause.needsNotified);
    if (!(cause && cause.needsNotified)) byId("l-notified").checked = false;
  }
  byId("l-country").addEventListener("change", function () {
    // times were typed on the other country's clock: clear them
    byId("l-occurred").value = ""; byId("l-given").value = "";
    causeOptions();
  });
  byId("l-cause").addEventListener("change", causeNote);
  byId("l-now").addEventListener("click", function () { byId("l-occurred").value = nowIn(byId("l-country").value); });
  function resetLoss() {
    lform.reset(); byId("l-supersedes").value = "";
    byId("loss-heading").textContent = "Record a crop loss";
    byId("loss-correcting").hidden = true; byId("l-cancel").hidden = true;
    byId("l-country").disabled = false;
    causeOptions();
  }
  byId("l-cancel").addEventListener("click", resetLoss);
  lform.addEventListener("submit", function (e) {
    e.preventDefault();
    var d = formData(lform); d.country = byId("l-country").value;
    api("POST", "/api/loss", d).then(function () {
      resetLoss(); flash("Loss saved. Its reporting window and pack are under Losses & packs.", "ok");
      return load().then(function () { showTab("losses"); });
    }).catch(fail);
  });
  function correctLoss(v) {
    var map = { "l-country": v.country, "l-occurred": v.occurredAt, "l-area": v.areaAffected, "l-farmer": v.farmer, "l-policy": v.policyRef, "l-crop": v.crop, "l-season": v.season, "l-region": v.region, "l-plot": v.plotRef, "l-insurer": v.insurer, "l-desc": v.description, "l-given": v.givenDeadline, "l-givenby": v.givenBy, "l-supersedes": v.id };
    Object.keys(map).forEach(function (k) { byId(k).value = map[k] || ""; });
    causeOptions();
    byId("l-cause").value = v.cause; causeNote();
    byId("l-notified").checked = !!v.stateNotified;
    byId("l-country").disabled = true;
    byId("loss-heading").textContent = "Correct a loss";
    var c = byId("loss-correcting");
    c.textContent = "This saves a new record that replaces record " + v.id + ". The old record stays visible, marked as corrected. The reporting window stays the one in force when the loss was first recorded.";
    c.hidden = false; byId("l-cancel").hidden = false;
    showTab("report");
    byId("l-occurred").focus();
  }

  /* ---------- losses ---------- */
  var windowText = { open: "Window open", passed: "Window passed", "on-time": "Reported on time", late: "Reported late", "no-deadline": "No deadline in this tool", reported: "Reported" };
  var windowColour = { open: "amber", passed: "red", "on-time": "green", late: "red", "no-deadline": "red", reported: "grey" };
  function drawLosses() {
    var box = byId("losses");
    clear(box);
    byId("losses-empty").hidden = state.losses.length > 0;
    state.losses.forEach(function (v) { box.appendChild(lossCard(v)); });
  }
  function lossCard(v) {
    var card = el("article", "item loss " + windowColour[v.window] + (v.supersededBy ? " superseded" : ""));
    var head = el("div", "item-head");
    head.appendChild(el("span", "chip " + windowColour[v.window], v.supersededBy ? "Corrected" : windowText[v.window]));
    head.appendChild(el("strong", null, v.crop + " · " + v.causeLabel));
    card.appendChild(head);
    if (v.supersededBy) card.appendChild(el("p", "msg", "Corrected by record " + v.supersededBy + ". Kept for the record; it no longer counts."));
    if (v.supersedes) card.appendChild(el("p", "hint", "Corrects record " + v.supersedes + "."));
    var dl = el("dl", "kv");
    function kv(k, val) { if (!val) return; dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, val)); }
    kv("Record", v.id);
    kv("Farmer", v.farmer);
    kv("Happened", v.occurredText + " (as you gave it)");
    kv("Recorded", v.recordedText + " (by the tool's clock)");
    kv("Report by", v.deadline ? v.deadline + " · " + v.deadlineFrom : "");
    card.appendChild(dl);
    if (!v.supersededBy) card.appendChild(el("p", "msg strong", v.message));
    if (v.warnings.length) {
      var w = el("div", "note");
      v.warnings.forEach(function (s) { w.appendChild(el("p", null, s)); });
      card.appendChild(w);
    }
    if (v.reports.length || v.corrected.length) {
      card.appendChild(el("h3", "sub", "Reports you recorded"));
      var ul = el("ul", "reports");
      v.reports.forEach(function (r) { ul.appendChild(reportItem(r, v, false)); });
      v.corrected.forEach(function (r) { ul.appendChild(reportItem(r, v, true)); });
      card.appendChild(ul);
    }
    if (v.supersededBy) return card;

    card.appendChild(el("h3", "sub", "Papers to gather (this tool's working list)"));
    var papers = el("ul", "papers");
    v.papers.forEach(function (p) {
      var li = el("li"), id = "pp-" + v.id + "-" + p.key;
      var cb = el("input"); cb.type = "checkbox"; cb.id = id; cb.value = p.key;
      cb.checked = v.gathered.indexOf(p.key) >= 0;
      cb.addEventListener("change", function () {
        var keys = Array.prototype.map.call(papers.querySelectorAll("input:checked"), function (x) { return x.value; });
        api("PUT", "/api/loss/papers", { lossId: v.id, gathered: keys }).then(function () { flash("Saved.", "ok"); }).catch(function (e) { cb.checked = !cb.checked; fail(e); });
      });
      var lab = el("label", null, p.label); lab.htmlFor = id;
      li.appendChild(cb); li.appendChild(lab); li.appendChild(el("span", "why", p.why));
      papers.appendChild(li);
    });
    card.appendChild(papers);

    card.appendChild(el("h3", "sub", "The report, prepared (not sent)"));
    var pre = el("pre", "pack", v.pack); pre.tabIndex = 0;
    pre.setAttribute("aria-label", "Prepared loss report text");
    card.appendChild(pre);
    var row = el("div", "btnrow");
    var dlink = el("a", "btn ghost", "Download as text"); dlink.href = "/api/loss/pack.txt?id=" + encodeURIComponent(v.id);
    var copy = el("button", "btn ghost", "Copy text"); copy.type = "button";
    copy.addEventListener("click", function () {
      navigator.clipboard.writeText(v.pack).then(function () { flash("Copied. It has not been sent.", "ok"); }, function () { fail(new Error("Could not copy: select the text and copy it by hand.")); });
    });
    var pr = el("button", "btn ghost", "Print"); pr.type = "button";
    pr.addEventListener("click", function () { printOnly(card); });
    var wa = el("a", "btn ghost", "Open in WhatsApp"); wa.href = "https://wa.me/?text=" + encodeURIComponent(v.short); wa.rel = "noreferrer"; wa.target = "_blank";
    var sms = el("a", "btn ghost", "Open as SMS"); sms.href = "sms:?body=" + encodeURIComponent(v.short);
    var fix = el("button", "btn ghost", "Correct this loss"); fix.type = "button";
    fix.addEventListener("click", function () { correctLoss(v); });
    [dlink, copy, pr, wa, sms, fix].forEach(function (b) { row.appendChild(b); });
    card.appendChild(row);
    card.appendChild(el("p", "hint", "WhatsApp and SMS open on your own device with the text filled in. You choose the recipient and press send. This tool does not know whether you did."));

    card.appendChild(reportForm(v, null));
    return card;
  }
  function reportItem(r, v, corrected) {
    var li = el("li", corrected ? "struck" : null);
    li.appendChild(el("span", null, (corrected ? "Corrected: " : "") + r.at.replace("T", " ") + " via " + r.channel + (r.reference ? ", reference " + r.reference : ", no reference") + (r.note ? " · " + r.note : "")));
    li.appendChild(el("span", "why", "recorded " + new Date(r.recordedAt).toLocaleString()));
    if (!corrected && !v.supersededBy) {
      var b = el("button", "small", "Correct"); b.type = "button";
      b.setAttribute("aria-label", "Correct the report entry of " + r.at);
      b.addEventListener("click", function () {
        var f = li.parentNode.parentNode.querySelector("form.report");
        f.querySelector("[name=supersedes]").value = r.id;
        f.querySelector(".report-title").textContent = "Correct the report entry of " + r.at.replace("T", " ");
        f.querySelector("[name=at]").focus();
      });
      li.appendChild(b);
    }
    return li;
  }
  function reportForm(v) {
    var f = el("form", "report"); f.noValidate = true;
    f.appendChild(el("h3", "sub report-title", "Record that you reported it"));
    var sup = el("input"); sup.type = "hidden"; sup.name = "supersedes"; f.appendChild(sup);
    var row = el("div", "row2");
    var a = field("When you reported it (" + zoneLabel(v.country) + ")", "datetime-local", "at", v.id);
    var ch = el("div", "field"), chl = el("label", null, "How"), cs = el("select");
    cs.name = "channel"; cs.id = "rc-" + v.id; chl.htmlFor = cs.id;
    // no default: a channel the user did not pick must not end up in the record
    var pick = el("option", null, "Choose how you reported"); pick.value = ""; cs.appendChild(pick);
    state.channels.forEach(function (c) { var o = el("option", null, c); o.value = c; cs.appendChild(o); });
    ch.appendChild(chl); ch.appendChild(cs);
    row.appendChild(a); row.appendChild(ch); f.appendChild(row);
    var row2 = el("div", "row2");
    row2.appendChild(field("Docket or reference number", "text", "reference", v.id));
    row2.appendChild(field("Note", "text", "note", v.id));
    f.appendChild(row2);
    var btns = el("div", "btnrow");
    var now = el("button", "btn ghost", "Reported just now"); now.type = "button";
    now.addEventListener("click", function () { f.querySelector("[name=at]").value = nowIn(v.country); });
    var save = el("button", "btn primary", "Save report entry"); save.type = "submit";
    btns.appendChild(now); btns.appendChild(save); f.appendChild(btns);
    f.addEventListener("submit", function (e) {
      e.preventDefault();
      var d = formData(f); d.lossId = v.id;
      api("POST", "/api/loss/report", d).then(function () { flash("Report entry saved.", "ok"); return load(); }).catch(fail);
    });
    return f;
  }
  function field(label, type, name, uid) {
    var d = el("div", "field"), l = el("label", null, label), i = el("input");
    i.type = type; i.name = name; i.id = "r" + name + "-" + uid; l.htmlFor = i.id; i.autocomplete = "off";
    d.appendChild(l);
    var wrap = el("div", "inp"); wrap.appendChild(i); d.appendChild(wrap);
    return d;
  }

  /* ---------- rules ---------- */
  function drawRules() {
    var box = byId("rules");
    clear(box);
    state.params.forEach(function (p) {
      var card = el("div", "item rule");
      var head = el("div", "item-head");
      head.appendChild(basisBadge(p.basis, p.overridden));
      head.appendChild(el("strong", null, p.name));
      card.appendChild(head);
      var f = el("div", "field"), id = "rule-" + p.key.replace(/\./g, "-");
      var l = el("label", null, p.unit + " "); l.htmlFor = id;
      l.appendChild(el("span", "hint", "published: " + p.default + " · from " + p.effective + " · source checked " + p.checked));
      var i = el("input"); i.type = "text"; i.inputMode = "decimal"; i.id = id; i.name = p.key; i.value = p.value; i.autocomplete = "off";
      f.appendChild(l); f.appendChild(i); card.appendChild(f);
      var src = el("p", "hint");
      p.source.split(" ; ").forEach(function (u) {
        var a = el("a", null, u); a.href = u; a.rel = "noreferrer"; a.target = "_blank";
        src.appendChild(a); src.appendChild(document.createTextNode(" "));
      });
      card.appendChild(src);
      box.appendChild(card);
    });
  }
  byId("rules-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var s = {};
    state.params.forEach(function (p) {
      var v = byId("rule-" + p.key.replace(/\./g, "-")).value.trim();
      if (v !== "" && v !== p.default) s[p.key] = v;
    });
    api("PUT", "/api/settings", { settings: s }).then(function () { flash("Figures saved. Losses already recorded keep their own reporting window.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- load ---------- */
  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-2").textContent = s.dataFile;
      drawBoard(); drawLosses(); drawRules();
      if (!byId("l-cause").options.length) causeOptions();
    }).catch(fail);
  }
  showCountryFields();
  load();
  // the board and the countdowns are worked out on the server's clock: refresh them each minute
  setInterval(function () {
    // do not wipe a half-typed report entry, a correction in progress (its hidden supersedes), or an unsaved figure
    var typed = Array.prototype.some.call(document.querySelectorAll("#panel-losses form input"), function (i) { return i.type !== "checkbox" && i.value; }) ||
      !!(state && state.params.some(function (p) { var i = byId("rule-" + p.key.replace(/\./g, "-")); return i && i.value !== p.value; }));
    if (!typed) load();
  }, 60000);
})();
