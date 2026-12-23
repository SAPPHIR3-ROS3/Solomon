(function () {
  "use strict";

  // Base layer: works without anime.js. motion.js (loaded after this file)
  // registers hooks on window.SolomonMotion to take over the visual side.
  document.documentElement.classList.add("js");

  var reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  var M = (window.SolomonMotion = window.SolomonMotion || {});

  function bindTabs(tabs, select) {
    tabs.forEach(function (tab, index) {
      tab.addEventListener("click", function () { select(tab); });
      tab.addEventListener("keydown", function (event) {
        var next;
        if (event.key === "ArrowRight") next = (index + 1) % tabs.length;
        else if (event.key === "ArrowLeft") next = (index + tabs.length - 1) % tabs.length;
        else if (event.key === "Home") next = 0;
        else if (event.key === "End") next = tabs.length - 1;
        else return;
        event.preventDefault();
        select(tabs[next]);
        tabs[next].focus();
      });
    });
  }

  // Install tabs and copy
  var install = document.querySelector("[data-install]");
  if (install) {
    var tabs = install.querySelectorAll("[data-cmd]");
    var target = install.querySelector("[data-cmd-target]");
    var copyBtn = install.querySelector("[data-copy]");
    var panel = install.querySelector("[role='tabpanel']");
    var copyStatus = install.querySelector("[data-copy-status]");

    function selectTab(tab) {
      tabs.forEach(function (t) {
        var selected = t === tab;
        t.setAttribute("aria-selected", String(selected));
        t.tabIndex = selected ? 0 : -1;
      });
      panel.setAttribute("aria-labelledby", tab.id);
      target.textContent = tab.getAttribute("data-cmd");
      if (M.onTab) M.onTab(target);
    }

    var platform = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || navigator.userAgent || "";
    var defaultTab = /win/i.test(platform) ? "install-tab-windows" : "install-tab-unix";
    tabs.forEach(function (tab) {
      if (tab.id === defaultTab) selectTab(tab);
    });

    bindTabs(tabs, selectTab);

    copyBtn.addEventListener("click", function () {
      var text = target.textContent;
      var done = function () {
        copyBtn.classList.add("done");
        copyStatus.textContent = "Install command copied.";
        if (M.onCopy) M.onCopy(copyBtn);
        setTimeout(function () { copyBtn.classList.remove("done"); }, 1600);
      };
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(done, function () {
          copyStatus.textContent = "Could not copy. Select and copy the command manually.";
        });
      } else {
        var area = document.createElement("textarea");
        area.value = text;
        document.body.appendChild(area);
        area.select();
        try { document.execCommand("copy"); done(); } catch (e) {}
        document.body.removeChild(area);
      }
    });
  }

  var scrollInstall = document.querySelector("[data-scroll-install]");
  if (scrollInstall && install) {
    scrollInstall.addEventListener("click", function (e) {
      e.preventDefault();
      install.scrollIntoView({ behavior: reduceMotion ? "auto" : "smooth", block: "center" });
    });
  }

  // Reveal on scroll. The observer decides *when*; if motion.js registered a
  // hook it decides *how*, otherwise the CSS transition in base.css runs.
  var reveals = Array.prototype.slice.call(document.querySelectorAll(".reveal"));

  function show(els, group) {
    if (M.onReveal && !reduceMotion) {
      M.onReveal(els, group);
    } else {
      els.forEach(function (el, i) { el.style.setProperty("--i", String(i)); el.classList.add("in"); });
    }
  }

  if ("IntersectionObserver" in window && !reduceMotion) {
    var grouped = [];
    var groups = [];
    document.querySelectorAll("[data-stagger]").forEach(function (group) {
      var kids = Array.prototype.filter.call(group.children, function (c) { return c.classList.contains("reveal"); });
      if (!kids.length) return;
      kids.forEach(function (k) { grouped.push(k); });
      groups.push([group, kids]);
    });
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        io.unobserve(entry.target);
        var hit = groups.filter(function (g) { return g[0] === entry.target; })[0];
        show(hit ? hit[1] : [entry.target], hit ? entry.target : null);
      });
    }, { rootMargin: "0px 0px -8% 0px" });
    groups.forEach(function (g) { io.observe(g[0]); });
    reveals.forEach(function (el) {
      if (el.closest(".hero")) { el.classList.add("in"); return; }
      if (grouped.indexOf(el) !== -1) return;
      io.observe(el);
    });
  } else {
    reveals.forEach(function (el) { el.classList.add("in"); });
  }

  // Active nav link while scrolling
  var navLinks = document.querySelectorAll("[data-nav] a[href^='#']");
  if (navLinks.length && "IntersectionObserver" in window) {
    var byId = {};
    navLinks.forEach(function (a) { byId[a.getAttribute("href").slice(1)] = a; });
    var nio = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        var link = byId[entry.target.id];
        if (!link || !entry.isIntersecting) return;
        navLinks.forEach(function (a) { a.classList.remove("active"); });
        link.classList.add("active");
      });
    }, { rootMargin: "-40% 0px -55% 0px" });
    Object.keys(byId).forEach(function (id) {
      var sec = document.getElementById(id);
      if (sec) nio.observe(sec);
    });
  }

  // Recorded demo
  var demo = document.querySelector("[data-demo]");
  if (!demo) return;
  var demoTabs = demo.querySelectorAll("[role='tab']");
  var demoVisible = false;

  function currentVideo() { return demo.querySelector("[role='tabpanel']:not([hidden]) video"); }

  function playCurrent() {
    if (reduceMotion || !demoVisible) return;
    var playing = currentVideo().play();
    if (playing) playing.catch(function () {});
  }

  function selectDemo(tab) {
    demoTabs.forEach(function (t) {
      var selected = t === tab;
      var panel = document.getElementById(t.getAttribute("aria-controls"));
      t.setAttribute("aria-selected", String(selected));
      t.tabIndex = selected ? 0 : -1;
      if (!selected) panel.querySelector("video").pause();
      panel.hidden = !selected;
    });
    playCurrent();
  }

  bindTabs(demoTabs, selectDemo);

  if ("IntersectionObserver" in window) {
    new IntersectionObserver(function (entries) {
      demoVisible = entries[entries.length - 1].isIntersecting;
      if (demoVisible) playCurrent();
      else currentVideo().pause();
    }, { threshold: 0.3 }).observe(demo);
  }
})();
