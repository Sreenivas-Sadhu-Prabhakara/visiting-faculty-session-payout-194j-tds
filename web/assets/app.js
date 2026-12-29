/* Visiting-faculty payout & TDS ledger: the local interface.
 *
 * Every rule and every sum lives in the Go package behind /api. This file
 * sends what was typed, as typed, and draws the answers. Everything is built
 * with createElement and textContent: names and notes are whatever the
 * operator typed and go into the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function byId(id) { return document.getElementById(id); }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function val(id) { return byId(id).value; }

  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
    if (msg) box.scrollIntoView({ block: "nearest" });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body, raw) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = raw ? "text/csv" : "application/json";
      opts.body = raw ? body : JSON.stringify(body);
    }
    return fetch(path, opts).then(function (res) {
      return res.json().then(function (data) {
        if (!res.ok) throw new Error((data && data.error) || ("the tool returned " + res.status));
        return data;
      });
    });
  }

  /* Display only: paise to "Rs 1,23,456.78". No arithmetic happens here. */
  function rs(paise) {
    var neg = paise < 0; if (neg) paise = -paise;
    var whole = String(Math.floor(paise / 100)), frac = String(paise % 100).padStart(2, "0");
    if (whole.length > 3) {
      var head = whole.slice(0, -3), tail = whole.slice(-3), parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      if (head) parts.unshift(head);
      whole = parts.join(",") + "," + tail;
    }
    return (neg ? "-" : "") + "Rs " + whole + "." + frac;
  }
  function pct(bp) { var s = (bp / 100).toFixed(2).replace(/\.?0+$/, ""); return s + "%"; }

  function option(select, value, label) {
    var o = el("option", null, label); o.value = value; select.appendChild(o); return o;
  }
  function fillSelect(id, items, placeholder, keep) {
    var s = byId(id), was = keep ? s.value : "";
    clear(s);
    if (placeholder !== null) option(s, "", placeholder);
    items.forEach(function (it) { option(s, it[0], it[1]); });
    if (was && Array.prototype.some.call(s.options, function (o) { return o.value === was; })) s.value = was;
  }

  function row(tbody, cells, cls) {
    var tr = el("tr", cls);
    var heads = tbody.parentNode.querySelectorAll("thead th");
    cells.forEach(function (c, i) {
      var td = el("td");
      if (heads[i]) {
        td.setAttribute("data-label", heads[i].textContent);
        if (heads[i].className.indexOf("num") >= 0) td.className = "num";
      }
      if (c && c.nodeType) td.appendChild(c);
      else if (Array.isArray(c)) c.forEach(function (x) { td.appendChild(x); });
      else td.textContent = c === undefined || c === null ? "" : String(c);
      tr.appendChild(td);
    });
    tbody.appendChild(tr);
    return tr;
  }
  function chip(text, kind) { return el("span", "chip" + (kind ? " " + kind : ""), text); }
  function button(text, fn) { var b = el("button", null, text); b.type = "button"; b.addEventListener("click", fn); return b; }
  function actsCell(buttons) { var td = el("span"); buttons.forEach(function (b) { td.appendChild(b); }); return td; }

  var state = null;
  var NATURES = [["professional", "Fees for professional services"], ["technical", "Fees for technical services"], ["custom", "My own classification"]];

  function facultyName(id) { var f = (state.faculty || []).filter(function (x) { return x.id === id; })[0]; return f ? f.name : id; }
  function batchName(id) { if (!id) return "Any batch"; var b = state.batches.filter(function (x) { return x.id === id; })[0]; return b ? b.name : id; }
  function natureLabel(n) {
    if (n === "custom") {
      var lbl = state && state.acts && state.acts["2025"].figures.customLabel;
      return lbl ? lbl + " (own classification)" : "Own classification";
    }
    var m = NATURES.filter(function (x) { return x[0] === n; })[0]; return m ? m[1] : n;
  }
  function today() { return state ? state.today : ""; }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "deposits") loadDeposits();
    if (name === "certs") loadQuarter();
    if (name === "costs") loadCosts();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- load ---------- */
  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      drawSelects(); drawAlerts(); drawPayouts(); drawSessions(); drawFaculty(); drawRates(); drawOpenings();
      drawBatches(); drawCollections(); drawChallans(); drawSettings(); drawActs();
    }).catch(fail);
  }

  function drawSelects() {
    var fac = state.faculty.map(function (f) { return [f.id, f.name]; });
    var bat = state.batches.map(function (b) { return [b.id, b.name]; });
    ["pay-faculty", "s-faculty", "r-faculty", "o-faculty"].forEach(function (id) { fillSelect(id, fac, "— choose —", true); });
    fillSelect("tt-faculty", fac, "Everyone", true);
    ["s-batch", "c-batch"].forEach(function (id) { fillSelect(id, bat, "— choose —", true); });
    fillSelect("r-batch", bat, "Any batch", true);
    ["r-nature", "o-nature", "ch-nature"].forEach(function (id) { fillSelect(id, NATURES, "— choose —", true); });
  }

  function drawAlerts() {
    var box = byId("alerts"); clear(box);
    function add(strong, text, warn) {
      var p = el("p", "alert" + (warn ? " warn" : "")); p.appendChild(el("strong", null, strong + " ")); p.appendChild(document.createTextNode(text)); box.appendChild(p);
    }
    ["1961", "2025"].forEach(function (a) {
      if (!state.acts[a].confirmed) add("DRAFT:", "the " + state.acts[a].rules.name + " figures are not confirmed. Nothing can be posted under that Act until you check them under Rules & settings.", true);
    });
    if (!state.settings.payerType) add("Not answered:", "who runs the centre (the payer test, under Rules & settings). Nothing can be posted until it is answered.", true);
    state.shortfalls.forEach(function (s) {
      add("Tax not deducted:", s.facultyName + ", " + s.fy + ", " + s.label + ": " + rs(s.short) + " was due and has not been deducted. Interest runs at 1% a month or part (" + s.section + ").");
    });
    var stale = state.payouts.filter(function (p) { return p.stale; });
    if (stale.length) add("Out of date:", stale.length + " posted payout(s) no longer match the timetable, rates or collections. See Payouts posted.");
    state.faculty.forEach(function (f) {
      if (f.lookAlikes && f.lookAlikes.length) add("Same person?", f.name + " looks like " + f.lookAlikes.join(", ") + ". If they are one person, the yearly limit is being split across records.", true);
    });
  }

  /* ---------- pay a month ---------- */
  var correcting = "";
  var lastStatement = null;

  function payRequest() {
    return { facultyId: val("pay-faculty"), period: val("pay-period"), creditDate: val("pay-credit"), paidDate: val("pay-paid"), supersedes: correcting };
  }
  // A worked statement belongs to the inputs it was worked on: change any of them and it goes.
  ["pay-faculty", "pay-period", "pay-credit", "pay-paid"].forEach(function (id) {
    byId(id).addEventListener("change", function () {
      if (id === "pay-faculty" || id === "pay-period") { if (!correcting) { byId("pay-credit").value = ""; byId("pay-paid").value = ""; } }
      lastStatement = null; clear(byId("statement")); byId("pay-post").disabled = true; byId("pay-print").disabled = true;
    });
  });

  byId("pay-form").addEventListener("submit", function (e) {
    e.preventDefault(); flash("");
    api("POST", "api/preview", payRequest()).then(function (st) {
      lastStatement = st; drawStatement(st);
      byId("pay-post").disabled = st.problems.length > 0;
      byId("pay-print").disabled = false;
    }).catch(fail);
  });

  byId("pay-post").addEventListener("click", function () {
    api("POST", "api/payout", payRequest()).then(function (p) {
      lastStatement = p.statement; drawStatement(p.statement, p);
      byId("pay-post").disabled = true;
      var s = p.statement, pay = !s.supersedes ? "Net to pay: " + rs(s.net)
        : "Corrects " + s.supersedes + (s.toPay < 0 ? ". Paid too much, to recover: " + rs(-s.toPay) : ". Still to pay: " + rs(s.toPay));
      flash("Posted as " + p.id + ". " + pay + (s.supersedes ? ". Tax for the month is now " + rs(s.tds) + ": TDS deposits shows what is still to deposit." : ". Tax to deposit by " + s.depositDue + ": " + rs(s.tds) + "."), "ok");
      stopCorrecting(); return load();
    }).catch(fail);
  });
  byId("pay-print").addEventListener("click", function () { window.print(); });
  byId("pay-cancel-correct").addEventListener("click", stopCorrecting);

  function stopCorrecting() {
    correcting = ""; byId("pay-correcting").hidden = true; byId("pay-cancel-correct").hidden = true;
    byId("pay-faculty").disabled = false; byId("pay-period").disabled = false;
  }
  function startCorrecting(p) {
    show("pay");
    correcting = p.id;
    var st = p.statement;
    byId("pay-faculty").value = st.facultyId; byId("pay-period").value = st.period;
    byId("pay-credit").value = st.creditDate; byId("pay-paid").value = st.paidDate || "";
    byId("pay-faculty").disabled = true; byId("pay-period").disabled = true;
    byId("pay-correcting").textContent = "Correcting " + p.id + ": the new payout will supersede it. Work it out, check it, then post.";
    byId("pay-correcting").hidden = false; byId("pay-cancel-correct").hidden = false;
    clear(byId("statement")); byId("pay-post").disabled = true;
    byId("pay-form").scrollIntoView({ block: "start" });
  }

  function kv(dl, k, v, big) { var d = el("div"); d.appendChild(el("dt", null, k)); d.appendChild(el("dd", big ? "big" : null, v)); dl.appendChild(d); }

  function drawStatement(st, posted) {
    var box = byId("statement"); clear(box);
    var card = el("div", "statement" + (st.draft ? " draft" : ""));
    if (st.draft) card.appendChild(el("p", "stamp", "DRAFT — figures not confirmed"));
    else if (!posted) card.appendChild(el("p", "stamp", "PREVIEW — not posted"));
    card.appendChild(el("h3", null, "Payout statement: " + (st.facultyName || "") + ", " + (st.period || "")));
    var meta = [];
    if (st.centre) meta.push(st.centre + (st.tan ? " (TAN " + st.tan + ")" : ""));
    if (posted) meta.push("Entry " + posted.id + ", recorded " + posted.recorded.replace("T", " ").replace("Z", " UTC"));
    if (meta.length) card.appendChild(el("p", "meta", meta.join(" · ")));

    if (st.problems.length) {
      card.appendChild(el("h4", null, "Cannot be posted yet"));
      var ul = el("ul", "problems"); st.problems.forEach(function (p) { ul.appendChild(el("li", null, p)); }); card.appendChild(ul);
    }
    if (!st.actName) { box.appendChild(card); return; }

    var dl = el("dl", "kv");
    kv(dl, "PAN", (st.pan || "none") + (st.panStatus !== "valid" ? " (" + st.panStatus + ")" : ""));
    kv(dl, "Credited", st.creditDate); kv(dl, "Paid", st.paidDate || "not yet");
    kv(dl, "Tax deducted on", st.deductionDate); kv(dl, "Financial year", st.fy); kv(dl, "Law", st.actName);
    card.appendChild(dl);

    if (st.lines.length) {
      var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
      var t = el("table", "breakdown stack"); var th = el("thead"); var hr = el("tr");
      ["Batch", "Pays", "Worked as", "Nature", "Amount"].forEach(function (h, i) { var c = el("th", i === 4 ? "num" : null, h); hr.appendChild(c); });
      th.appendChild(hr); t.appendChild(th); var tb = el("tbody"); t.appendChild(tb);
      st.lines.forEach(function (l) { row(tb, [l.batchName, { session: "Per session", hour: "Per hour", share: "Share of collections" }[l.basis], l.detail, natureLabel(l.nature), rs(l.amount)]); });
      wrap.appendChild(t); card.appendChild(wrap);
    }

    st.categories.forEach(function (c) {
      var d = el("div", "cat");
      d.appendChild(el("h4", null, c.label + (c.section ? " · " + c.section : "") + (c.code ? " · payment code " + c.code : "")));
      d.appendChild(el("p", null, c.reason));
      var dl2 = el("dl", "kv");
      kv(dl2, "This payout", rs(c.gross)); kv(dl2, "Earlier this year", rs(c.earlierGross)); kv(dl2, "Year so far", rs(c.yearGross));
      kv(dl2, "Yearly limit", rs(c.threshold)); kv(dl2, "Rate", pct(c.rateBP) + (c.noPan ? " (no valid PAN)" : ""));
      kv(dl2, "Tax due to date", rs(c.requiredToDate)); kv(dl2, "Deducted before", rs(c.deductedBefore)); kv(dl2, "Deducted now", rs(c.deducted));
      if (c.shortfall) kv(dl2, "NOT deducted", rs(c.shortfall));
      d.appendChild(dl2); card.appendChild(d);
    });

    var tot = el("dl", "kv");
    kv(tot, "Gross fee", rs(st.gross), true); kv(tot, "Tax deducted", rs(st.tds), true);
    if (!st.supersedes) kv(tot, "Net to pay", rs(st.net), true);
    else { // a correction: the month's net, what the replaced payout paid, and only the difference to settle
      kv(tot, "Corrected net for the month", rs(st.net), true);
      kv(tot, "Net of " + st.supersedes + (st.priorPaid ? ", paid " + st.priorPaid : ", not marked paid"), rs(st.priorNet), true);
      kv(tot, st.toPay < 0 ? "Paid too much: recover" : "Still to pay", rs(Math.abs(st.toPay)), true);
    }
    card.appendChild(tot);
    if (st.tds > 0) card.appendChild(el("p", "meta", "Deposit " + rs(st.tds) + " by " + st.depositDue + ". It is reported in " + st.returnForm + " and goes on the faculty member's " + st.certificateForm + "."));
    if (st.payerTest) card.appendChild(el("p", "meta", st.payerTest));
    if (st.warnings.length) {
      var wl = el("ul", "warnings"); st.warnings.forEach(function (w) { wl.appendChild(el("li", null, w)); }); card.appendChild(wl);
    }
    card.appendChild(el("p", "meta", "Fees only: GST, if the faculty member charges it, is not part of this figure. Money is worked in whole paise and rounded half up to the paisa."));
    box.appendChild(card);
  }

  function drawPayouts() {
    var tb = byId("payouts-table").querySelector("tbody"); clear(tb);
    var list = state.payouts.slice().reverse();
    byId("payouts-empty").hidden = list.length > 0;
    list.forEach(function (p) {
      if (p.kind === "void") {
        row(tb, [p.id, "", "", "", "", "", "", chip("voids " + p.supersedes, "warn"), el("span", "sub2", p.reason)], "gone");
        return;
      }
      var st = p.statement, stateCell;
      if (!p.active) stateCell = chip("superseded by " + p.replacedBy);
      else if (p.stale) stateCell = [chip("out of date", "bad"), el("span", "sub2", p.stale)];
      else stateCell = chip("in force", "ok");
      var acts = [];
      if (p.active) {
        acts.push(button("View", function () { show("pay"); lastStatement = st; drawStatement(st, p); byId("pay-print").disabled = false; byId("statement").scrollIntoView({ block: "start" }); }));
        acts.push(button("Correct", function () { startCorrecting(p); }));
        acts.push(button("Void", function () {
          var why = window.prompt("Why is " + p.id + " being voided? The entry stays on the ledger, marked void.");
          if (!why) return;
          api("POST", "api/void", { id: p.id, reason: why }).then(function () { flash(p.id + " voided.", "ok"); return load(); }).catch(fail);
        }));
      }
      var tr = row(tb, [p.id, st.facultyName, st.period, st.act === "2025" ? "2025 Act" : "1961 Act", rs(st.gross), rs(st.tds), rs(st.net), stateCell, actsCell(acts)], p.active ? "" : "gone");
      tr.lastChild.className = "acts";
    });
  }

  /* ---------- timetable ---------- */
  byId("session-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "api/session", { date: val("s-date"), facultyId: val("s-faculty"), batchId: val("s-batch"), minutes: val("s-minutes"), topic: val("s-topic"), status: val("s-status") })
      .then(function (s) { flash("Session added for " + s.date + ".", "ok"); byId("s-topic").value = ""; if (!val("tt-month")) byId("tt-month").value = s.date.slice(0, 7); return load(); }).catch(fail);
  });
  byId("s-import").addEventListener("click", function () {
    var file = byId("s-file").files[0];
    if (!file) { flash("Choose a CSV file first.", "bad"); return; }
    file.text().then(function (text) { return api("POST", "api/sessions.csv", text, true); })
      .then(function (r) { flash(r.imported + " session(s) imported.", "ok"); byId("s-file").value = ""; return load(); }).catch(fail);
  });
  ["tt-month", "tt-faculty"].forEach(function (id) { byId(id).addEventListener("change", drawSessions); });

  function drawSessions() {
    var m = val("tt-month"), f = val("tt-faculty");
    var tb = byId("sessions-table").querySelector("tbody"); clear(tb);
    var list = state.sessions.filter(function (s) { return (!m || s.date.slice(0, 7) === m) && (!f || s.facultyId === f); })
      .sort(function (a, b) { return a.date < b.date ? -1 : a.date > b.date ? 1 : 0; });
    var counts = { scheduled: 0, delivered: 0, cancelled: 0 };
    list.forEach(function (s) {
      if (counts[s.status] !== undefined) counts[s.status]++;
      var kinds = { scheduled: "warn", delivered: "ok", cancelled: "", "void": "" };
      var acts = [];
      if (s.status !== "void") {
        ["delivered", "cancelled", "scheduled"].forEach(function (to) {
          if (to !== s.status) acts.push(button(to, function () { setStatus(s, to); }));
        });
        acts.push(button("entered in error", function () { setStatus(s, "void"); }));
      }
      var tr = row(tb, [s.date, facultyName(s.facultyId), batchName(s.batchId), s.minutes, s.topic, chip(s.status === "void" ? "void (error)" : s.status, kinds[s.status]), actsCell(acts)], s.status === "void" ? "gone" : "");
      tr.lastChild.className = "acts";
    });
    byId("sessions-empty").hidden = list.length > 0;
    var c = byId("tt-counts"); clear(c);
    [["scheduled", "Still scheduled", counts.scheduled > 0], ["delivered", "Delivered", false], ["cancelled", "Cancelled", false]].forEach(function (x) {
      var d = el("div", "c" + (x[2] ? " bad" : "")); d.appendChild(el("div", "n", counts[x[0]])); d.appendChild(el("div", "l", x[1])); c.appendChild(d);
    });
  }
  function setStatus(s, to) {
    var note = "";
    if (to === "void" || to === "cancelled") { note = window.prompt("Note for this change (optional):") || ""; }
    api("POST", "api/session/status", { id: s.id, status: to, note: note }).then(load).catch(fail);
  }

  /* ---------- faculty ---------- */
  byId("faculty-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var fy = today() ? state.fy : "";
    var existing = state.faculty.filter(function (x) { return x.id === val("f-id"); })[0];
    var expect = existing ? existing.expectAbove.filter(function (y) { return y !== fy; }) : [];
    if (byId("f-expect").checked) expect.push(fy);
    api("PUT", "api/faculty", { id: val("f-id"), name: val("f-name"), pan: val("f-pan"), panInoperative: byId("f-inop").checked, expectAbove: expect, note: val("f-note") })
      .then(function (f) { flash((existing ? "Saved " : "Added ") + f.name + ".", "ok"); clearFaculty(); return load(); }).catch(fail);
  });
  function clearFaculty() {
    ["f-id", "f-name", "f-pan", "f-note"].forEach(function (id) { byId(id).value = ""; });
    byId("f-inop").checked = false; byId("f-expect").checked = false;
    byId("f-save").textContent = "Add faculty member"; byId("f-clear").hidden = true;
  }
  byId("f-clear").addEventListener("click", clearFaculty);
  function drawFaculty() {
    var tb = byId("faculty-table").querySelector("tbody"); clear(tb);
    byId("faculty-empty").hidden = state.faculty.length > 0;
    byId("f-expect").parentNode.lastChild.textContent = " I expect fees in " + state.fy + " to go over the yearly limit: deduct from the first payment";
    state.faculty.forEach(function (f) {
      var kind = f.panStatus === "valid" ? "ok" : "bad";
      var st = [chip(f.panStatus === "valid" ? "valid shape" : f.panStatus + ": 20%", kind)];
      if (f.lookAlikes.length) st.push(el("span", "sub2", "looks like " + f.lookAlikes.join(", ")));
      if (f.expectAbove.length) st.push(el("span", "sub2", "deducts from the start in " + f.expectAbove.join(", ")));
      var tr = row(tb, [f.name, f.pan || "—", st, f.note, actsCell([button("Edit", function () {
        byId("f-id").value = f.id; byId("f-name").value = f.name; byId("f-pan").value = f.pan; byId("f-note").value = f.note;
        byId("f-inop").checked = f.panInoperative; byId("f-expect").checked = f.expectAbove.indexOf(state.fy) >= 0;
        byId("f-save").textContent = "Save changes"; byId("f-clear").hidden = false; byId("f-name").focus();
      })])]);
      tr.lastChild.className = "acts";
    });
  }

  /* ---------- rates ---------- */
  byId("r-basis").addEventListener("change", function () {
    var share = val("r-basis") === "share";
    byId("r-share-field").hidden = !share; byId("r-amount-field").hidden = share;
    byId("r-amount").value = ""; byId("r-share").value = "";
    byId("r-amount-field").querySelector(".hint").textContent = val("r-basis") === "hour" ? "Rs an hour" : "Rs a session";
  });
  byId("rate-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "api/rate", { facultyId: val("r-faculty"), batchId: val("r-batch"), basis: val("r-basis"), amount: val("r-amount"), share: val("r-share"), nature: val("r-nature"), from: val("r-from"), note: val("r-note") })
      .then(function (r) { flash("Rate card " + r.id + " added, from " + r.from + ".", "ok"); byId("r-amount").value = ""; byId("r-share").value = ""; byId("r-note").value = ""; return load(); }).catch(fail);
  });
  function drawRates() {
    var tb = byId("rates-table").querySelector("tbody"); clear(tb);
    byId("rates-empty").hidden = state.rates.length > 0;
    state.rates.slice().reverse().forEach(function (r) {
      var pays = r.basis === "share" ? pct(r.shareBP) + " of collections" : rs(r.unit) + (r.basis === "hour" ? " an hour" : " a session");
      row(tb, [facultyName(r.facultyId), batchName(r.batchId), r.from, [el("span", null, pays), el("span", "sub2", r.note)], natureLabel(r.nature),
        r.superseded ? chip("corrected by a later card") : chip(r.id)], r.superseded ? "gone" : "");
    });
  }

  /* ---------- openings ---------- */
  byId("opening-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "api/opening", { facultyId: val("o-faculty"), fy: val("o-fy"), nature: val("o-nature"), gross: val("o-gross"), tds: val("o-tds"), note: val("o-note") })
      .then(function () { flash("Opening amount added.", "ok"); ["o-gross", "o-tds", "o-note"].forEach(function (id) { byId(id).value = ""; }); return load(); }).catch(fail);
  });
  function drawOpenings() {
    var tb = byId("openings-table").querySelector("tbody"); clear(tb);
    var list = state.openings.filter(function (o) { return !o.voidOf; });
    byId("openings-empty").hidden = list.length > 0;
    list.forEach(function (o) {
      var active = state.activeOpenings.indexOf(o.id) >= 0;
      var acts = active ? [button("Withdraw", function () {
        var why = window.prompt("Why is this opening amount being withdrawn? It stays on the ledger, marked withdrawn.");
        if (!why) return;
        api("POST", "api/opening", { voidOf: o.id, note: why }).then(load).catch(fail);
      })] : [chip("withdrawn")];
      var tr = row(tb, [facultyName(o.facultyId), o.fy, natureLabel(o.nature), rs(o.gross), rs(o.tds), o.note, actsCell(acts)], active ? "" : "gone");
      tr.lastChild.className = "acts";
    });
  }

  /* ---------- batches & collections ---------- */
  byId("batch-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/batch", { id: val("b-id"), name: val("b-name"), course: val("b-course") })
      .then(function (b) { flash("Saved batch " + b.name + ".", "ok"); clearBatch(); return load(); }).catch(fail);
  });
  function clearBatch() { byId("b-id").value = ""; byId("b-name").value = ""; byId("b-course").value = ""; byId("b-save").textContent = "Add batch"; byId("b-clear").hidden = true; }
  byId("b-clear").addEventListener("click", clearBatch);
  function drawBatches() {
    var tb = byId("batches-table").querySelector("tbody"); clear(tb);
    byId("batches-empty").hidden = state.batches.length > 0;
    state.batches.forEach(function (b) {
      var tr = row(tb, [b.name, b.course, actsCell([button("Rename", function () {
        byId("b-id").value = b.id; byId("b-name").value = b.name; byId("b-course").value = b.course;
        byId("b-save").textContent = "Save changes"; byId("b-clear").hidden = false; byId("b-name").focus();
      })])]);
      tr.lastChild.className = "acts";
    });
  }
  byId("collection-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "api/collection", { batchId: val("c-batch"), month: val("c-month"), amount: val("c-amount"), note: val("c-note") })
      .then(function (c) { flash("Recorded " + rs(c.amount) + " for " + batchName(c.batchId) + ", " + c.month + ".", "ok"); byId("c-amount").value = ""; byId("c-note").value = ""; return load(); }).catch(fail);
  });
  function drawCollections() {
    var tb = byId("collections-table").querySelector("tbody"); clear(tb);
    byId("collections-empty").hidden = state.collections.length > 0;
    state.collections.slice().reverse().forEach(function (c) {
      row(tb, [batchName(c.batchId), c.month, rs(c.amount), c.recorded.replace("T", " ").replace("Z", " UTC"), c.note, c.current ? chip("in force", "ok") : chip("replaced")], c.current ? "" : "gone");
    });
  }

  /* ---------- deposits ---------- */
  byId("d-asof").addEventListener("change", loadDeposits);
  function loadDeposits() {
    if (!state) return;
    var asOf = val("d-asof");
    api("GET", "api/deposits" + (asOf ? "?asOf=" + encodeURIComponent(asOf) : "")).then(drawDeposits).catch(fail);
  }
  function drawDeposits(d) {
    var sf = byId("shortfalls"); clear(sf);
    state.shortfalls.forEach(function (s) {
      var p = el("p", "alert"); p.appendChild(el("strong", null, "Tax not deducted: "));
      p.appendChild(document.createTextNode(s.facultyName + ", " + s.fy + ", " + s.label + ": " + rs(s.required) + " was due, " + rs(s.deducted) + " deducted, " + rs(s.short) + " short. Take it from the next payout, or pay it from the centre's funds. Interest at 1% a month or part runs on tax not deducted (" + s.section + ")."));
      sf.appendChild(p);
    });
    var box = byId("deposit-months"); clear(box);
    if (!d.months.length) { box.appendChild(el("p", "empty", "No tax has been deducted yet, so there is nothing to deposit. This is not a finding that nothing is owed: payouts below the yearly limit deduct nothing until the limit is crossed.")); return; }
    d.months.forEach(function (m) {
      var c = el("div", "month " + m.state);
      var h = el("h4"); h.appendChild(el("span", null, m.month + " · " + m.label)); if (m.code) h.appendChild(chip("code " + m.code)); h.appendChild(chip(m.state.replace("-", " "), { overdue: "bad", late: "warn", "not-due": "warn", "on-time": "ok" }[m.state]));
      c.appendChild(h);
      c.appendChild(el("p", "state-text", m.text));
      c.appendChild(el("p", null, "Deducted " + rs(m.deducted) + " · deposited " + rs(m.deposited) + (m.outstanding ? " · outstanding " + rs(m.outstanding) : "") + " · due " + m.due + " (" + m.depositRule + ")"));
      if (m.excess) c.appendChild(el("p", null, "Deposited " + rs(m.excess) + " more than the deductions in force for this month (perhaps after a payout was voided or corrected)."));
      if (m.interestHigh) c.appendChild(el("p", null, "Interest, estimated: " + rs(m.interestHigh) + ". " + m.interestNote));
      if (m.atRisk) c.appendChild(el("p", null, "About " + rs(m.atRisk) + " of the fee expense (30% of the fees whose tax is not deposited) can be disallowed if it is still not deposited when you file the income-tax return. Check current rules."));
      var ul = el("ul", "plain");
      m.deductions.forEach(function (x) { ul.appendChild(el("li", null, x.date + " · " + x.facultyName + " · " + rs(x.amount) + " deducted, " + rs(x.deposited) + " deposited (" + x.payoutId + ")")); });
      c.appendChild(ul);
      box.appendChild(c);
    });
  }
  byId("challan-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("POST", "api/challan", { month: val("ch-month"), nature: val("ch-nature"), date: val("ch-date"), amount: val("ch-amount"), bsr: val("ch-bsr"), serial: val("ch-serial"), note: "" })
      .then(function () { flash("Deposit recorded.", "ok"); ["ch-amount", "ch-bsr", "ch-serial"].forEach(function (id) { byId(id).value = ""; }); return load().then(loadDeposits); }).catch(fail);
  });
  function drawChallans() {
    var tb = byId("challans-table").querySelector("tbody"); clear(tb);
    var list = state.challans.filter(function (c) { return !c.voidOf; });
    byId("challans-empty").hidden = list.length > 0;
    list.slice().reverse().forEach(function (c) {
      var active = state.activeChallans.indexOf(c.id) >= 0;
      var acts = active ? [button("Withdraw", function () {
        var why = window.prompt("Why is this deposit entry being withdrawn? It stays on the ledger, marked withdrawn.");
        if (!why) return;
        api("POST", "api/challan", { voidOf: c.id, note: why }).then(function () { return load().then(loadDeposits); }).catch(fail);
      })] : [];
      var tr = row(tb, [c.month, natureLabel(c.nature), c.date, rs(c.amount), c.bsr, c.serial, active ? chip("in force", "ok") : chip("withdrawn"), actsCell(acts)], active ? "" : "gone");
      tr.lastChild.className = "acts";
    });
  }

  /* ---------- certificates ---------- */
  function quarterQuery() { return "?fy=" + encodeURIComponent(val("q-fy").trim()) + "&q=" + encodeURIComponent(val("q-q")); }
  ["q-fy", "q-q"].forEach(function (id) { byId(id).addEventListener("change", function () { byId("q-csv").href = "api/quarter.csv" + quarterQuery(); clear(byId("quarter")); }); });
  byId("q-run").addEventListener("click", loadQuarter);
  byId("q-print").addEventListener("click", function () { window.print(); });
  function loadQuarter() {
    if (!state) return;
    if (!val("q-fy")) { byId("q-fy").value = state.fy; byId("q-q").value = String(currentQuarter()); }
    byId("q-csv").href = "api/quarter.csv" + quarterQuery();
    api("GET", "api/quarter" + quarterQuery()).then(drawQuarter).catch(fail);
  }
  function currentQuarter() { var m = parseInt(state.today.slice(5, 7), 10); return ((m + 8) % 12 - (m + 8) % 12 % 3) / 3 + 1; }
  function drawQuarter(q) {
    var box = byId("quarter"); clear(box);
    var head = el("div", "statement");
    head.appendChild(el("h3", null, q.fy + " Q" + q.q + " · " + q.actName));
    head.appendChild(el("p", "meta", (q.centre || "Centre name not set") + (q.tan ? " · TAN " + q.tan : " · TAN not set")));
    var dl = el("dl", "kv");
    kv(dl, "Quarterly statement", q.returnForm); kv(dl, "Due", q.returnDue); kv(dl, "Certificate", q.certificateForm); kv(dl, "Due", q.certificateDue);
    head.appendChild(dl);
    head.appendChild(el("p", "meta", q.lateFee));
    head.appendChild(el("p", "meta", "This is this tool's own working layout, for preparing and checking the statement. It is not the prescribed form. The certificate you give is the one downloaded from TRACES."));
    box.appendChild(head);
    if (!q.certificates.length) box.appendChild(el("p", "empty", "No tax was deducted in this quarter, so there is no certificate to prepare. This is not a finding that nothing was due: check the shortfall alerts and the payouts."));
    q.certificates.forEach(function (c) {
      var d = el("div", "cat");
      d.appendChild(el("h4", null, c.facultyName + " · PAN " + (c.pan || "none") + " · " + c.label + (c.section ? " · " + c.section : "") + (c.code ? " · code " + c.code : "")));
      d.appendChild(chip(c.ready ? "inputs complete" : "not ready", c.ready ? "ok" : "bad"));
      c.problems.forEach(function (p) { d.appendChild(el("p", null, p)); });
      var ul = el("ul", "plain");
      c.rows.forEach(function (r) {
        var chs = r.challans.map(function (s) {
          var ch = c.challanList.filter(function (x) { return x.id === s.challanId; })[0];
          return rs(s.amount) + " by challan BSR " + (ch ? ch.bsr : "?") + " / " + s.date + " / serial " + (ch ? ch.serial : "?");
        }).join("; ");
        ul.appendChild(el("li", null, r.date + " (for " + r.period + "): paid or credited " + rs(r.gross) + ", deducted " + rs(r.tds) + " at " + pct(r.rateBP) + ". " + (chs || "NOT DEPOSITED")));
      });
      d.appendChild(ul);
      d.appendChild(el("p", null, "Quarter: paid or credited " + rs(c.gross) + ", deducted " + rs(c.tds) + ", deposited " + rs(c.deposited) + "."));
      box.appendChild(d);
    });
    if (q.nilDeduction.length) box.appendChild(el("p", "meta", "Paid in this quarter with nothing deducted (below the yearly limit, or the payer test): " + q.nilDeduction.join(", ") + "."));
  }

  /* ---------- costs ---------- */
  byId("k-run").addEventListener("click", loadCosts);
  byId("k-fy").addEventListener("change", function () { byId("k-csv").href = "api/costs.csv?fy=" + encodeURIComponent(val("k-fy").trim()); });
  function loadCosts() {
    if (!state) return;
    if (!val("k-fy")) byId("k-fy").value = state.fy;
    byId("k-csv").href = "api/costs.csv?fy=" + encodeURIComponent(val("k-fy").trim());
    api("GET", "api/costs?fy=" + encodeURIComponent(val("k-fy").trim())).then(drawCosts).catch(fail);
  }
  function table(heads, rows) {
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack"), th = el("thead"), hr = el("tr");
    heads.forEach(function (h) { hr.appendChild(el("th", /^(Gross|TDS|Net|Sessions|Hours)$/.test(h) ? "num" : null, h)); });
    th.appendChild(hr); t.appendChild(th); var tb = el("tbody"); t.appendChild(tb);
    rows.forEach(function (r) { row(tb, r); });
    wrap.appendChild(t); return wrap;
  }
  function hrs(min) { return (Math.round(min * 100 / 60) / 100).toFixed(2); }
  function drawCosts(c) {
    var box = byId("costs"); clear(box);
    c.stale.forEach(function (s) { var p = el("p", "alert"); p.appendChild(el("strong", null, "Out of date: ")); p.appendChild(document.createTextNode(s)); box.appendChild(p); });
    c.unpaid.forEach(function (u) { var p = el("p", "alert warn"); p.appendChild(el("strong", null, "Not yet paid: ")); p.appendChild(document.createTextNode(u.facultyName + ", " + u.month + ": " + u.sessions + " delivered session(s) are in no payout, so they are not in these totals.")); box.appendChild(p); });
    var dl = el("dl", "kv"); var s = el("div", "statement");
    kv(dl, "Gross", rs(c.total.gross), true); kv(dl, "TDS", rs(c.total.tds), true); kv(dl, "Net paid", rs(c.total.net), true); kv(dl, "Sessions", c.total.sessions, true);
    s.appendChild(el("h3", null, "Visiting faculty cost, " + c.fy)); s.appendChild(dl); box.appendChild(s);
    if (!c.byFaculty.length) { box.appendChild(el("p", "empty", "No payouts posted for months in " + c.fy + ".")); return; }
    box.appendChild(el("h3", "sub", "By faculty member"));
    box.appendChild(table(["Faculty", "Sessions", "Hours", "Gross", "TDS", "Net"], c.byFaculty.map(function (r) { return [r.name, r.sessions, hrs(r.minutes), rs(r.gross), rs(r.tds), rs(r.net)]; })));
    box.appendChild(el("h3", "sub", "By batch"));
    box.appendChild(el("p", "hint", "A batch carries the gross fee of the lines taught in it. Tax is worked per person, not per batch, so it is not split by batch."));
    box.appendChild(table(["Batch", "Sessions", "Hours", "Gross"], c.byBatch.map(function (r) { return [r.name, r.sessions, hrs(r.minutes), rs(r.gross)]; })));
    box.appendChild(el("h3", "sub", "By month"));
    box.appendChild(table(["Month", "Sessions", "Gross", "TDS", "Net"], c.byMonth.map(function (r) { return [r.name, r.sessions, rs(r.gross), rs(r.tds), rs(r.net)]; })));
  }

  /* ---------- settings & figures ---------- */
  byId("st-payer").addEventListener("change", function () { byId("st-turnover").hidden = val("st-payer") !== "individual"; });
  byId("settings-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var t = {}; Object.keys(state.settings.turnoverAbove).forEach(function (k) { t[k] = state.settings.turnoverAbove[k]; });
    var fy = val("st-fy").trim();
    if (val("st-payer") === "individual" && fy) t[fy] = val("st-above");
    api("PUT", "api/settings", { centre: val("st-centre"), tan: val("st-tan"), payerType: val("st-payer"), turnoverAbove: t })
      .then(function () { flash("Settings saved.", "ok"); byId("st-above").value = ""; return load(); }).catch(fail);
  });
  function drawSettings() {
    var s = state.settings;
    byId("st-centre").value = s.centre; byId("st-tan").value = s.tan; byId("st-payer").value = s.payerType;
    byId("st-turnover").hidden = s.payerType !== "individual";
    if (!val("st-fy")) byId("st-fy").value = state.fy;
    var ul = byId("st-answers"); clear(ul);
    Object.keys(s.turnoverAbove).sort().forEach(function (fy) {
      ul.appendChild(el("li", null, fy + ": " + (s.turnoverAbove[fy] === "yes" ? "turnover above the limit, deducts" : "turnover not above the limit, does not deduct under this rule")));
    });
    if (!val("o-fy")) byId("o-fy").value = state.fy;
  }

  function figInput(form, id, label, hint, value) {
    var f = el("div", "field"); var l = el("label", null, label + " "); l.htmlFor = id; l.appendChild(el("span", "hint", hint)); f.appendChild(l);
    var w = el("div", "inp"); var i = el("input"); i.type = "text"; i.id = id; i.value = value; w.appendChild(i); f.appendChild(w); form.appendChild(f);
  }
  function drawActs() {
    var box = byId("acts"); clear(box);
    ["2025", "1961"].forEach(function (a) {
      var info = state.acts[a], r = info.rules, f = info.figures;
      var c = el("div", "act");
      var h = el("h3"); h.appendChild(el("span", null, r.name)); h.appendChild(chip(info.confirmed ? "confirmed by " + info.confirmation.by + ", " + info.confirmation.at.slice(0, 10) : "not confirmed: statements are DRAFT", info.confirmed ? "ok" : "warn"));
      if (info.overridden) h.appendChild(chip("your own figures", "warn"));
      c.appendChild(h);
      c.appendChild(el("p", "hint", a === "2025" ? "For tax deducted (earlier of credit or payment) from 1 April 2026: " + r.section.professional + ", " + r.noPanSection + ", " + r.returnForm + ", " + r.certificateForm + ", " + r.depositRule + ", " + r.interestSection + ", " + r.lateFeeSection + "." :
        "For tax deducted from 1 April 2025 to 31 March 2026 (earlier dates are refused): " + r.section.professional + ", " + r.noPanSection + ", " + r.returnForm + ", " + r.certificateForm + ", " + r.depositRule + ", " + r.interestSection + ", " + r.lateFeeSection + "."));
      var form = el("form"); form.autocomplete = "off";
      var g = el("div", "row2"); form.appendChild(g);
      figInput(g, "fx-pro-" + a, "Professional fees", "%", (f.professionalBP / 100).toString());
      figInput(g, "fx-tech-" + a, "Technical fees", "%", (f.technicalBP / 100).toString());
      var g2 = el("div", "row2"); form.appendChild(g2);
      figInput(g2, "fx-thr-" + a, "Yearly limit, each nature", "Rs", (f.threshold / 100).toFixed(2));
      figInput(g2, "fx-nopan-" + a, "No valid PAN", "%", (f.noPanBP / 100).toString());
      var g3 = el("div", "row3"); form.appendChild(g3);
      figInput(g3, "fx-cl-" + a, "Your own classification", "name, blank = none", f.customLabel);
      figInput(g3, "fx-cr-" + a, "Its rate", "%", f.customLabel ? (f.customBP / 100).toString() : "");
      figInput(g3, "fx-ct-" + a, "Its yearly limit", "Rs", f.customLabel ? (f.customThreshold / 100).toFixed(2) : "");
      form.appendChild(el("p", "hint", "Your own classification has no section printed and no single-payment limit. Its rate and limit are yours to source. Check current rules."));
      var br = el("div", "btnrow");
      var save = el("button", "btn ghost", "Save figures"); save.type = "submit"; br.appendChild(save);
      var by = el("input"); by.type = "text"; by.id = "fx-by-" + a; by.placeholder = "Your name"; by.setAttribute("aria-label", "Name of the person confirming the " + r.name + " figures");
      var conf = el("button", "btn primary", "I have checked these figures: confirm"); conf.type = "button";
      br.appendChild(by); br.appendChild(conf);
      form.appendChild(br);
      form.addEventListener("submit", function (e) {
        e.preventDefault();
        api("PUT", "api/figures", { act: a, professional: val("fx-pro-" + a), technical: val("fx-tech-" + a), threshold: val("fx-thr-" + a), noPan: val("fx-nopan-" + a), customLabel: val("fx-cl-" + a), customRate: val("fx-cr-" + a), customThreshold: val("fx-ct-" + a) })
          .then(function () { flash("Figures saved. Confirm them before posting.", "ok"); return load(); }).catch(fail);
      });
      conf.addEventListener("click", function () {
        api("POST", "api/confirm", { act: a, by: by.value }).then(function () { flash(r.name + " figures confirmed.", "ok"); return load(); }).catch(fail);
      });
      c.appendChild(form);
      var src = el("ul", "src");
      r.sources.forEach(function (s) {
        var li = el("li", null, s.figure + " — "); var link = el("a", null, s.url); link.href = s.url; link.rel = "noreferrer"; li.appendChild(link); li.appendChild(document.createTextNode(" (" + s.checked + ")")); src.appendChild(li);
      });
      c.appendChild(src);
      box.appendChild(c);
    });
  }

  load();
})();
