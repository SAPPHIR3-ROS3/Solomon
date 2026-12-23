(function () {
  "use strict";

  var root = document.querySelector("[data-permissions]");
  if (!root) return;

  var limits = [
    { key: "files", name: "Files", levels: [
      ["No access", "Only the files you attach to the chat."],
      ["Workspace", "The project you opened, nothing else."],
      ["User", "Your home folder, including its configuration."],
      ["System", "Every file your account can reach."]
    ] },
    { key: "web", name: "Web", levels: [
      ["No access", "Web access is disabled."],
      ["Ask first", "Every web request waits for you."],
      ["Ask for new links", "Links and sections you approved open again without asking."],
      ["Open web", "Web requests never wait for you."]
    ] },
    { key: "usage", name: "Usage", levels: [
      ["Read only", "No changes and no commands."],
      ["Ask first", "Every change and command waits for you, and commands stay in the sandbox."],
      ["Ask for execution", "Works freely in the sandbox. Leaving it needs your approval."],
      ["Full access", "Commands run directly on your computer, beyond the Files limit."]
    ] }
  ];

  var presets = [
    ["Default", { files: 1, web: 1, usage: 2 }],
    ["Just look", { files: 1, web: 0, usage: 0 }],
    ["Approve everything", { files: 1, web: 1, usage: 1 }],
    ["Full trust", { files: 3, web: 3, usage: 3 }]
  ];

  var ALLOW = "allow", ASK = "ask", BLOCK = "block";
  var labels = { allow: "Goes ahead", ask: "Asks you", block: "Blocked", yes: "You allowed it", no: "You denied it" };

  var requests = [
    ["Read a project file", "src/login.go", function (s) { return s.files >= 1 ? ALLOW : BLOCK; }],
    ["Edit that file", "src/login.go", function (s) { return s.files >= 1 ? [BLOCK, ASK, ALLOW, ALLOW][s.usage] : BLOCK; }],
    ["Read a file in your home", "~/notes/ideas.md", function (s) { return s.files >= 2 ? ALLOW : BLOCK; }],
    ["Run a command", "go test ./...", function (s) { return [BLOCK, ASK, ALLOW, ALLOW][s.usage]; }],
    ["Run it outside the sandbox", "systemctl status nginx", function (s) { return [BLOCK, BLOCK, ASK, ALLOW][s.usage]; }],
    ["Open a link you approved", "go.dev/doc", function (s) { return [BLOCK, ASK, ALLOW, ALLOW][s.web]; }],
    ["Open a new link", "example.com/article", function (s) { return [BLOCK, ASK, ASK, ALLOW][s.web]; }]
  ];

  var state = Object.assign({}, presets[0][1]);
  var answers = {};

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text) node.textContent = text;
    return node;
  }

  var presetBar = el("div", "perm-presets");
  presetBar.setAttribute("role", "group");
  presetBar.setAttribute("aria-label", "Example settings");
  var presetButtons = presets.map(function (preset) {
    var button = el("button", "", preset[0]);
    button.type = "button";
    button.addEventListener("click", function () {
      state = Object.assign({}, preset[1]);
      answers = {};
      update();
    });
    presetBar.appendChild(button);
    return button;
  });

  var controls = el("div", "perm-controls");
  var rails = limits.map(function (limit) {
    var set = el("fieldset", "perm-limit");
    set.appendChild(el("legend", "", limit.name));
    var rail = el("div", "perm-rail");
    rail.appendChild(el("span", "perm-thumb"));
    var note = el("p", "perm-note");
    note.id = "perm-note-" + limit.key;
    set.setAttribute("aria-describedby", note.id);
    var inputs = limit.levels.map(function (level, index) {
      var label = el("label");
      var input = el("input");
      input.type = "radio";
      input.name = "perm-" + limit.key;
      input.addEventListener("change", function () {
        state[limit.key] = index;
        answers = {};
        update();
      });
      label.appendChild(input);
      label.appendChild(el("span", "", level[0]));
      rail.appendChild(label);
      return input;
    });
    set.appendChild(rail);
    set.appendChild(note);
    controls.appendChild(set);
    return { limit: limit, rail: rail, note: note, inputs: inputs };
  });

  var log = el("div", "perm-log");
  log.appendChild(el("h3", "", "What happens when the agent tries to…"));
  var list = el("ul");
  var rows = requests.map(function (request, index) {
    var row = el("li");
    var what = el("div", "perm-what");
    what.appendChild(el("strong", "", request[0]));
    what.appendChild(el("code", "", request[1]));
    var status = el("span", "perm-status");
    var actions = el("span", "perm-actions");
    [["yes", "Allow"], ["no", "Deny"]].forEach(function (choice) {
      var button = el("button", "perm-" + choice[0], choice[1]);
      button.type = "button";
      button.setAttribute("aria-label", choice[1] + ": " + request[0]);
      button.addEventListener("click", function () {
        answers[index] = choice[0];
        row.tabIndex = -1;
        row.focus();
        update();
      });
      actions.appendChild(button);
    });
    row.appendChild(what);
    row.appendChild(actions);
    row.appendChild(status);
    list.appendChild(row);
    return { row: row, status: status, actions: actions };
  });
  log.appendChild(list);
  var summary = el("p", "perm-summary");
  summary.setAttribute("role", "status");
  log.appendChild(summary);

  function update() {
    rails.forEach(function (item) {
      var level = state[item.limit.key];
      item.inputs[level].checked = true;
      item.rail.setAttribute("data-level", String(level));
      item.note.textContent = item.limit.levels[level][1];
    });
    presetButtons.forEach(function (button, index) {
      var preset = presets[index][1];
      var active = Object.keys(preset).every(function (key) { return preset[key] === state[key]; });
      button.setAttribute("aria-pressed", String(active));
    });
    var count = { allow: 0, ask: 0, block: 0 };
    rows.forEach(function (item, index) {
      var outcome = requests[index][2](state);
      var shown = outcome === ASK && answers[index] ? answers[index] : outcome;
      count[{ yes: ALLOW, no: BLOCK }[shown] || shown] += 1;
      item.row.setAttribute("data-outcome", shown);
      item.status.textContent = labels[shown];
      item.actions.hidden = shown !== ASK;
    });
    summary.textContent = "Allowed: " + count.allow + " · Waiting for you: " + count.ask + " · Blocked: " + count.block;
  }

  var panel = el("div", "perm reveal");
  panel.appendChild(presetBar);
  panel.appendChild(controls);
  panel.appendChild(log);
  root.replaceWith(panel);
  update();
})();
