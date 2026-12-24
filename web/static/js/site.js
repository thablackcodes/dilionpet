(() => {
  const transferSheet = document.querySelector("[data-transfer-sheet]");
  if (transferSheet) {
    const status = transferSheet.querySelector("[data-transfer-copy-status]");
    transferSheet.querySelectorAll("[data-copy-transfer]").forEach((button) => {
      button.hidden = false;
      button.addEventListener("click", async () => {
        const value = button.dataset.copyTransfer;
        try {
          if (navigator.clipboard && window.isSecureContext) {
            await navigator.clipboard.writeText(value);
          } else {
            const field = document.createElement("textarea");
            field.value = value;
            field.setAttribute("readonly", "");
            field.style.cssText = "position:fixed;opacity:0";
            transferSheet.appendChild(field);
            field.select();
            const copied = document.execCommand("copy");
            field.remove();
            button.focus();
            if (!copied) throw new Error("Copy unavailable");
          }
          status.textContent = button.getAttribute("aria-label") === "Copy account number" ? "Account number copied." : "Payment reference copied.";
        } catch {
          status.textContent = "Could not copy automatically. Select and copy the details above.";
        }
      });
    });

    if (typeof HTMLDialogElement !== "undefined" && typeof HTMLDialogElement.prototype.showModal === "function") {
      const dialog = document.createElement("dialog");
      dialog.className = "transfer-dialog";
      dialog.setAttribute("aria-labelledby", "transfer-title");
      dialog.appendChild(transferSheet);
      document.body.appendChild(dialog);
      const close = transferSheet.querySelector("[data-close-transfer]");
      const opener = document.querySelector("[data-open-transfer]");
      close.hidden = false;
      close.autofocus = true;
      const open = () => {
        if (dialog.open) return;
        dialog.showModal();
        document.body.classList.add("has-transfer-dialog");
      };
      opener?.addEventListener("click", (event) => { event.preventDefault(); open(); });
      close.addEventListener("click", () => dialog.close());
      dialog.addEventListener("click", (event) => {
        if (event.target !== dialog) return;
        const bounds = dialog.getBoundingClientRect();
        if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) dialog.close();
      });
      dialog.addEventListener("close", () => {
        document.body.classList.remove("has-transfer-dialog");
        opener?.focus({ preventScroll: true });
      });
      if (new URLSearchParams(window.location.search).get("payment") === "1") open();
    }
  }

  const toggle = document.querySelector("[data-nav-toggle]");
  const nav = document.querySelector("[data-nav]");
  if (toggle && nav) {
    toggle.addEventListener("click", () => {
      const open = nav.classList.toggle("is-open");
      toggle.setAttribute("aria-expanded", open ? "true" : "false");
      toggle.setAttribute("aria-label", open ? "Close menu" : "Open menu");
    });
    nav.querySelectorAll("a").forEach((link) => {
      link.addEventListener("click", () => {
        nav.classList.remove("is-open");
        toggle.setAttribute("aria-expanded", "false");
        toggle.setAttribute("aria-label", "Open menu");
      });
    });
    document.addEventListener("keydown", (e) => {
      if (e.key !== "Escape" || !nav.classList.contains("is-open")) return;
      nav.classList.remove("is-open");
      toggle.setAttribute("aria-expanded", "false");
      toggle.setAttribute("aria-label", "Open menu");
      toggle.focus();
    });
    document.addEventListener("click", (e) => {
      if (!nav.classList.contains("is-open") || nav.contains(e.target) || toggle.contains(e.target)) return;
      nav.classList.remove("is-open");
      toggle.setAttribute("aria-expanded", "false");
      toggle.setAttribute("aria-label", "Open menu");
    });
  }

  if (nav) {
    const header = document.querySelector(".site-header");
    const navLinks = [...nav.querySelectorAll(":scope > a")];
    if (navLinks.length && header) {
      const glow = document.createElement("span");
      glow.className = "nav-glow";
      glow.setAttribute("aria-hidden", "true");
      nav.prepend(glow);

      const activeNavLink = () => navLinks.find((a) => a.classList.contains("is-active")) || navLinks[0];
      const moveNavGlow = (el) => {
        if (!el || !el.offsetWidth) return;
        glow.style.width = `${el.offsetWidth}px`;
        glow.style.height = `${el.offsetHeight}px`;
        glow.style.transform = `translate(${el.offsetLeft}px, ${el.offsetTop}px)`;
      };

      requestAnimationFrame(() => moveNavGlow(activeNavLink()));
      navLinks.forEach((link) => {
        link.addEventListener("pointerenter", () => moveNavGlow(link));
        link.addEventListener("focus", () => moveNavGlow(link));
      });
      nav.addEventListener("pointerleave", () => moveNavGlow(activeNavLink()));
      nav.addEventListener("focusout", (e) => {
        if (!nav.contains(e.relatedTarget)) moveNavGlow(activeNavLink());
      });
      window.addEventListener("resize", () => moveNavGlow(activeNavLink()));

      const onScroll = () => header.classList.toggle("is-scrolled", window.scrollY > 24);
      window.addEventListener("scroll", onScroll, { passive: true });
      onScroll();
    }
  }

  const searchToggle = document.querySelector("[data-search-toggle]");
  const searchForm = document.getElementById("nav-search");
  const searchInput = document.getElementById("nav-q");
  const searchResults = document.getElementById("nav-search-results");
  if (searchToggle && searchForm) {
    let searchTimer;
    let searchController;
    let searchVersion = 0;
    const cancelSuggestions = () => {
      clearTimeout(searchTimer);
      searchController?.abort();
      searchVersion += 1;
      searchResults?.removeAttribute("aria-busy");
    };
    const loadSuggestions = () => {
      cancelSuggestions();
      const q = searchInput?.value.trim();
      if (!searchResults || !q || searchForm.hidden) {
        if (searchResults) searchResults.replaceChildren();
        return;
      }
      const version = searchVersion;
      const message = document.createElement("p");
      message.className = "search-suggest-empty";
      message.textContent = "Searching…";
      searchResults.replaceChildren(message);
      searchResults.setAttribute("aria-busy", "true");
      searchTimer = setTimeout(async () => {
        searchController = new AbortController();
        try {
          const response = await fetch("/search/suggest?" + new URLSearchParams({ q }), { signal: searchController.signal });
          if (!response.ok) throw new Error("Search failed");
          const html = await response.text();
          if (version === searchVersion && !searchForm.hidden) searchResults.innerHTML = html;
        } catch (error) {
          if (error.name !== "AbortError" && version === searchVersion) {
            message.textContent = "Suggestions couldn’t load. Press Search to see all results, or try again.";
            searchResults.replaceChildren(message);
          }
        } finally {
          if (version === searchVersion) searchResults.removeAttribute("aria-busy");
        }
      }, 200);
    };
    searchInput?.addEventListener("input", (event) => { if (!event.isComposing) loadSuggestions(); });
    searchInput?.addEventListener("compositionend", loadSuggestions);
    searchInput?.addEventListener("search", loadSuggestions);
    const closeSearch = () => {
      cancelSuggestions();
      searchForm.setAttribute("hidden", "");
      searchToggle.setAttribute("aria-expanded", "false");
      if (searchResults) searchResults.replaceChildren();
    };
    searchToggle.addEventListener("click", () => {
      const willOpen = searchForm.hasAttribute("hidden");
      if (willOpen) {
        searchForm.removeAttribute("hidden");
        searchToggle.setAttribute("aria-expanded", "true");
        searchInput?.focus();
        loadSuggestions();
      } else {
        closeSearch();
      }
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && !searchForm.hasAttribute("hidden")) {
        closeSearch();
      }
    });
    document.addEventListener("click", (e) => {
      if (searchForm.hasAttribute("hidden")) return;
      if (searchForm.contains(e.target) || searchToggle.contains(e.target)) return;
      closeSearch();
    });
  }

  const reveal = () => {
    const nodes = document.querySelectorAll(".reveal:not(.is-visible)");
    if (!nodes.length) return;
    if (!("IntersectionObserver" in window)) {
      nodes.forEach((el) => el.classList.add("is-visible"));
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (!entry.isIntersecting) return;
          entry.target.classList.add("is-visible");
          io.unobserve(entry.target);
        });
      },
      { rootMargin: "0px 0px -8% 0px", threshold: 0.08 }
    );
    nodes.forEach((el) => io.observe(el));
  };

  reveal();

  const categoryBar = document.querySelector(".category-bar");
  if (categoryBar) {
    const links = [...categoryBar.querySelectorAll("a")];
    if (links.length) {
      const glow = document.createElement("span");
      glow.className = "category-glow";
      glow.setAttribute("aria-hidden", "true");
      categoryBar.prepend(glow);

      const activeLink = () => links.find((a) => a.classList.contains("is-active")) || links[0];
      const moveGlow = (el) => {
        if (!el) return;
        glow.style.width = `${el.offsetWidth}px`;
        glow.style.height = `${el.offsetHeight}px`;
        glow.style.transform = `translate(${el.offsetLeft}px, ${el.offsetTop}px)`;
      };

      requestAnimationFrame(() => moveGlow(activeLink()));
      links.forEach((link) => {
        link.addEventListener("pointerenter", () => moveGlow(link));
        link.addEventListener("focus", () => moveGlow(link));
        link.addEventListener("pointermove", (e) => {
          const r = link.getBoundingClientRect();
          link.style.setProperty("--spot-x", `${((e.clientX - r.left) / r.width) * 100}%`);
          link.style.setProperty("--spot-y", `${((e.clientY - r.top) / r.height) * 100}%`);
        });
      });
      categoryBar.addEventListener("pointerleave", () => moveGlow(activeLink()));
      categoryBar.addEventListener("focusout", (e) => {
        if (!categoryBar.contains(e.relatedTarget)) moveGlow(activeLink());
      });
      categoryBar.addEventListener("keydown", (e) => {
        if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
        const i = links.indexOf(document.activeElement);
        if (i < 0) return;
        e.preventDefault();
        const step = e.key === "ArrowRight" ? 1 : -1;
        links[(i + step + links.length) % links.length].focus();
      });
      window.addEventListener("resize", () => moveGlow(activeLink()));
    }
  }

  const promo = document.querySelector("[data-promo]");
  if (promo) {
    const copy = promo.querySelector(".promo-copy");
    const eyebrow = promo.querySelector("[data-promo-eyebrow]");
    const title = promo.querySelector("[data-promo-title]");
    const body = promo.querySelector("[data-promo-body]");
    const slides = [
      {
        eyebrow: "Still picking?",
        title: "We’ll help you choose.",
        body: "Send a quick WhatsApp — breed, size, or a photo — and we’ll suggest what fits.",
      },
      {
        eyebrow: "New to the shelf?",
        title: "Start with what they eat.",
        body: "Tell us your dog’s age and size — we’ll point you to a bag that makes sense.",
      },
      {
        eyebrow: "Treat run?",
        title: "We’ve got the good stuff.",
        body: "From chews to beds — ping us if you want a fast shortlist before you buy.",
      },
      {
        eyebrow: "Restock day",
        title: "Ask what’s in again.",
        body: "Message for what’s back on the shelf — no guessing, no wasted trip.",
      },
      {
        eyebrow: "Not sure on size?",
        title: "Send a pic. Sorted.",
        body: "Collars, beds, bowls — a photo goes a long way. We’ll reply with options.",
      },
    ];
    let i = 0;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const apply = () => {
      const s = slides[i % slides.length];
      if (eyebrow) eyebrow.textContent = s.eyebrow;
      if (title) title.textContent = s.title;
      if (body) body.textContent = s.body;
    };
    if (!reduce && eyebrow && title && body) {
      setInterval(() => {
        copy?.classList.add("is-fading");
        window.setTimeout(() => {
          i += 1;
          apply();
          copy?.classList.remove("is-fading");
        }, 320);
      }, 4500);
    }
  }

  document.querySelectorAll("[data-tip-rotator]").forEach((rotator) => {
    const slides = [...rotator.querySelectorAll("[data-tip-slide]")];
    const controls = rotator.querySelector("[data-tip-controls]");
    const previous = rotator.querySelector("[data-tip-prev]");
    const next = rotator.querySelector("[data-tip-next]");
    const pause = rotator.querySelector("[data-tip-pause]");
    const count = rotator.querySelector("[data-tip-count]");
    if (slides.length < 2 || !controls || !previous || !next || !pause) return;

    const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let index = slides.findIndex((slide) => !slide.hidden);
    if (index < 0) index = 0;
    let timer = null;
    let userPaused = false;
    let resumeOnPointerLeave = false;

    const show = (newIndex, announce = false) => {
      index = (newIndex + slides.length) % slides.length;
      slides.forEach((slide, slideIndex) => { slide.hidden = slideIndex !== index; });
      if (count) count.textContent = `${index + 1} of ${slides.length}`;
      rotator.setAttribute("aria-live", announce ? "polite" : "off");
    };
    const stopTimer = () => {
      if (timer !== null) window.clearInterval(timer);
      timer = null;
    };
    const startTimer = () => {
      stopTimer();
      if (reduceMotion || userPaused || document.hidden) return;
      rotator.setAttribute("aria-live", "off");
      timer = window.setInterval(() => show(index + 1), 10000);
      pause.textContent = "Pause";
      pause.setAttribute("aria-label", "Pause automatic tip rotation");
    };
    const pauseForInteraction = () => {
      userPaused = true;
      stopTimer();
      pause.textContent = "Resume";
      pause.setAttribute("aria-label", "Resume automatic tip rotation");
    };

    show(index);
    controls.hidden = false;
    if (reduceMotion) {
      pause.hidden = true;
    } else {
      startTimer();
    }
    previous.addEventListener("click", () => {
      pauseForInteraction();
      show(index - 1, true);
    });
    next.addEventListener("click", () => {
      pauseForInteraction();
      show(index + 1, true);
    });
    pause.addEventListener("click", () => {
      userPaused = !userPaused;
      if (userPaused) {
        stopTimer();
        pause.textContent = "Resume";
        pause.setAttribute("aria-label", "Resume automatic tip rotation");
      } else {
        startTimer();
      }
    });
    rotator.addEventListener("mouseenter", () => {
      resumeOnPointerLeave = timer !== null;
      stopTimer();
    });
    rotator.addEventListener("mouseleave", () => {
      if (resumeOnPointerLeave && !userPaused) startTimer();
      resumeOnPointerLeave = false;
    });
    rotator.addEventListener("focusin", () => {
      pauseForInteraction();
    });
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) stopTimer();
      else if (!userPaused && !reduceMotion) startTimer();
    });
  });

  const marquees = document.querySelectorAll("[data-marquee] .testimonial-marquee-track");
  if (marquees.length && "IntersectionObserver" in window) {
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          entry.target.style.animationPlayState = entry.isIntersecting
            ? "running"
            : "paused";
        });
      },
      { threshold: 0.05 }
    );
    marquees.forEach((track) => io.observe(track));
  }

  document.querySelectorAll("[data-carousel]").forEach((root) => {
    const track = root.querySelector("[data-carousel-track]");
    const prev = root.querySelector("[data-carousel-prev]");
    const next = root.querySelector("[data-carousel-next]");
    if (!track) return;
    let index = 0;
    const cards = () => [...track.children];
    const perView = () => {
      if (window.innerWidth <= 560) return 1;
      if (window.innerWidth <= 860) return 2;
      return 3;
    };
    const maxIndex = () => Math.max(0, cards().length - perView());
    const go = (dir) => {
      index = Math.min(maxIndex(), Math.max(0, index + dir));
      const card = cards()[0];
      if (!card) return;
      const step = card.getBoundingClientRect().width + 16;
      track.style.transform = `translateX(-${index * step}px)`;
    };
    prev?.addEventListener("click", () => go(-1));
    next?.addEventListener("click", () => go(1));
    window.addEventListener("resize", () => go(0));
  });

  const scrollShopIntoView = () => {
    const wrap = document.getElementById("product-grid-wrap");
    if (!wrap) return;
    const header = document.querySelector(".site-header");
    const offset = (header ? header.offsetHeight : 68) + 12;
    const top = wrap.getBoundingClientRect().top + window.scrollY - offset;
    window.scrollTo({ top: Math.max(0, top), behavior: "smooth" });
  };

  document.querySelectorAll("[data-gallery-stage]").forEach((stage) => {
    const root = stage.closest(".product-detail-media");
    const main = stage.querySelector("[data-gallery-main]");
    const prev = stage.querySelector("[data-gallery-prev]");
    const next = stage.querySelector("[data-gallery-next]");
    if (!root || !main) return;
    const thumbs = [...root.querySelectorAll("[data-gallery-thumb]")];
    const counter = stage.querySelector("[data-gallery-count]");
    if (thumbs.length < 2) return;
    // Warm the browser cache so clicking a thumbnail swaps instantly instead
    // of waiting for the full-size photo to download.
    thumbs.forEach((thumb) => {
      if (!thumb.dataset.src) return;
      const img = new Image();
      img.src = thumb.dataset.src;
    });
    let index = 0;
    const show = (i) => {
      index = (i + thumbs.length) % thumbs.length;
      main.src = thumbs[index].dataset.src;
      thumbs.forEach((t, ti) => t.classList.toggle("is-active", ti === index));
      if (counter) counter.textContent = `${index + 1} / ${thumbs.length}`;
    };
    prev?.addEventListener("click", () => show(index - 1));
    next?.addEventListener("click", () => show(index + 1));
    thumbs.forEach((t, ti) => t.addEventListener("click", () => show(ti)));
    document.addEventListener("keydown", (e) => {
      if (root.closest("main") && !document.querySelector("input:focus, textarea:focus, select:focus")) {
        if (e.key === "ArrowLeft") show(index - 1);
        if (e.key === "ArrowRight") show(index + 1);
      }
    });
  });

  document.querySelectorAll("[data-copy-link]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const value = btn.dataset.copyLink || window.location.href;
      const original = btn.textContent;
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(value);
        } else {
          const field = document.createElement("textarea");
          field.value = value;
          field.setAttribute("readonly", "");
          field.style.cssText = "position:fixed;opacity:0";
          document.body.appendChild(field);
          field.select();
          document.execCommand("copy");
          field.remove();
        }
        btn.textContent = "Copied!";
      } catch {
        btn.textContent = "Copy failed";
      }
      setTimeout(() => { btn.textContent = original; }, 1600);
    });
  });

  document.body.addEventListener("htmx:beforeRequest", (e) => {
    const target = e.detail.target;
    if (target && target.id === "product-grid-wrap") {
      target.classList.add("is-loading");
    }
  });

  document.body.addEventListener("htmx:afterSwap", (e) => {
    reveal();
    const target = e.detail.target;
    if (target && target.id === "product-grid-wrap") {
      target.classList.remove("is-loading");
      const filterToggle = document.getElementById("shop-filter-toggle");
      if (filterToggle && filterToggle.checked) filterToggle.checked = false;
      scrollShopIntoView();
    }
  });

  document.body.addEventListener("htmx:responseError", (e) => {
    const target = e.detail.target;
    if (target && target.id === "product-grid-wrap") {
      target.classList.remove("is-loading");
    }
  });
})();
