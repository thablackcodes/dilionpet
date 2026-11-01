(() => {
  document.querySelectorAll("[data-password-toggle]").forEach((btn) => {
    const input = document.getElementById(btn.getAttribute("aria-controls") || "admin-password");
    if (!input) return;
    const show = btn.querySelector(".eye-show");
    const hide = btn.querySelector(".eye-hide");
    btn.addEventListener("click", () => {
      const open = input.type === "password";
      input.type = open ? "text" : "password";
      btn.setAttribute("aria-label", open ? "Hide password" : "Show password");
      if (show) show.hidden = open;
      if (hide) hide.hidden = !open;
    });
  });

  const nav = document.querySelector(".admin-nav");
  if (nav) watchOrders(nav);

  const MAX_PHOTOS = 5;
  document.querySelectorAll("[data-gallery]").forEach((gallery) => {
    const input = gallery.querySelector("[data-images-input]");
    const btn = gallery.querySelector("[data-images-btn]");
    const grid = gallery.querySelector("[data-gallery-grid]") || gallery;
    if (!input) return;

    const items = () => [...grid.querySelectorAll("[data-gallery-item]")]
      .filter((el) => !el.hasAttribute("data-gallery-new"));
    const totalItems = () => grid.querySelectorAll("[data-gallery-item]").length;

    function refresh() {
      const count = totalItems();
      if (btn) btn.hidden = count >= MAX_PHOTOS;
    }

    function syncFiles(files) {
      const dt = new DataTransfer();
      files.forEach((f) => dt.items.add(f));
      input.files = dt.files;
      [...grid.querySelectorAll("[data-gallery-item][data-gallery-new]")]
        .forEach((el, i) => el.dataset.galleryIndex = String(i));
    }

    gallery.addEventListener("click", (e) => {
      const remove = e.target.closest("[data-gallery-remove]");
      if (!remove) return;
      const item = remove.closest("[data-gallery-item]");
      if (!item) return;
      if (item.hasAttribute("data-gallery-new")) {
        const files = Array.from(input.files || []);
        files.splice(Number(item.dataset.galleryIndex || 0), 1);
        syncFiles(files);
      }
      item.remove();
      refresh();
    });

    input.addEventListener("change", () => {
      const files = Array.from(input.files || []);
      const room = MAX_PHOTOS - items().length;
      const chosen = files.slice(0, room);
      if (files.length > room) {
        alert("You can add up to " + MAX_PHOTOS + " photos per product.");
        syncFiles(chosen);
      }
      grid.querySelectorAll("[data-gallery-item][data-gallery-new]").forEach((el) => el.remove());
      chosen.forEach((file, i) => {
        const item = document.createElement("div");
        item.className = "admin-gallery-item";
        item.setAttribute("data-gallery-item", "");
        item.setAttribute("data-gallery-new", "");
        item.dataset.galleryIndex = String(i);
        item.innerHTML =
          '<img src="' + URL.createObjectURL(file) + '" alt="New photo">' +
          '<button type="button" class="admin-gallery-remove" data-gallery-remove aria-label="Remove photo">×</button>';
        grid.appendChild(item);
      });
      refresh();
    });

    refresh();
  });

  const variants = document.querySelector("[data-variants]");
  if (variants) {
    const category = document.querySelector("[data-category-select]");
    const CANNED = new Set(["CANNED_FOOD", "CAT_CANNED_FOOD"]);
    const CAGES = "CAGES";
    const cageSizeSection = document.querySelector("[data-cage-size-section]");
    const cageSizeInput = document.querySelector("[data-cage-size-input]");
    const weightSection = variants.querySelector('[data-variant-section="weight"]');
    const cansSection = variants.querySelector('[data-variant-section="cans"]');
    const priceInput = document.querySelector("[data-price-input]");
    const priceLabel = document.querySelector("[data-price-label]");
    const priceHint = document.querySelector("[data-price-hint]");
    const quantityLabel = document.querySelector("[data-quantity-label]");
    const stockHint = document.querySelector("[data-stock-hint]");
    const stockInput = document.querySelector("[data-stock-input]");

    function showSection(section, show) {
      if (!section) return;
      section.hidden = !show;
      section.querySelectorAll("input, button").forEach((el) => {
        el.disabled = !show;
      });
    }

    function weightPrices() {
      const prices = [];
      variants.querySelectorAll('[data-variant-rows="weight"] .admin-variant-row').forEach((row) => {
        const kg = parseFloat(row.querySelector('[name="weight_kg"]')?.value);
        const price = parseFloat(row.querySelector('[name="weight_price"]')?.value);
        if (kg > 0 && !Number.isNaN(price) && price >= 0) prices.push(price);
      });
      return prices;
    }

    function syncFields() {
      const canned = !!category && CANNED.has(category.value);
      const prices = weightPrices();
      const hasWeights = !canned && (!category || category.value !== CAGES) && prices.length > 0;

      if (priceInput) {
        priceInput.readOnly = hasWeights;
        priceInput.classList.toggle("is-readonly", hasWeights);
        if (hasWeights) priceInput.value = String(Math.min(...prices));
      }
      if (priceLabel) priceLabel.textContent = hasWeights ? "Starting price (₦)" : "Price (₦)";
      if (priceHint) {
        priceHint.textContent = hasWeights
          ? "Set automatically from your cheapest weight option below."
          : "The price customers pay for one unit.";
      }
      if (quantityLabel) {
        quantityLabel.textContent = canned ? "Stock (cans)" : hasWeights ? "Stock (kg)" : "Quantity";
      }
      if (stockInput) {
        stockInput.step = hasWeights ? "0.001" : "1";
        stockInput.inputMode = hasWeights ? "decimal" : "numeric";
      }
      if (stockHint) {
        stockHint.textContent = canned
          ? "Enter the total number of cans in stock, e.g. 24 for four 6-can packs."
          : hasWeights
            ? "Enter the shared stock pool in kg. Orders subtract the selected size; decimals are supported."
            : "Enter how many units you have in stock.";
      }
    }

    function syncCategory() {
      const canned = !!category && CANNED.has(category.value);
      const cages = !!category && category.value === CAGES;
      showSection(weightSection, !canned && !cages);
      showSection(cansSection, canned);
      showSection(cageSizeSection, cages);
      if (cageSizeInput) cageSizeInput.required = cages;
      syncFields();
    }

    function updateEmpty() {
      variants.querySelectorAll("[data-variant-rows]").forEach((rows) => {
        const key = rows.getAttribute("data-variant-rows");
        const empty = variants.querySelector('[data-variant-empty="' + key + '"]');
        if (empty) empty.hidden = rows.querySelectorAll(".admin-variant-row").length > 0;
      });
      syncFields();
    }

    variants.addEventListener("input", (e) => {
      if (e.target.matches('[name="weight_kg"], [name="weight_price"]')) syncFields();
    });

    variants.addEventListener("click", (e) => {
      const add = e.target.closest("[data-variant-add]");
      if (add) {
        const key = add.getAttribute("data-variant-add");
        const rows = variants.querySelector('[data-variant-rows="' + key + '"]');
        const template = variants.querySelector('[data-variant-template="' + key + '"]');
        if (!rows || !template) return;
        const row = template.content.firstElementChild.cloneNode(true);
        rows.appendChild(row);
        updateEmpty();
        const first = row.querySelector("input");
        if (first) first.focus();
        return;
      }
      const remove = e.target.closest("[data-variant-remove]");
      if (remove) {
        const row = remove.closest(".admin-variant-row");
        if (row) row.remove();
        updateEmpty();
      }
    });

    if (category) category.addEventListener("change", syncCategory);
    syncCategory();
    updateEmpty();
  }

  function watchOrders(nav) {
    const soundBtn = nav.querySelector("[data-order-sound]");
    const badge = nav.querySelector("[data-order-badge]");
    const ordersLink = badge ? badge.closest("a") : null;
    let audioCtx = null;
    let armed = false;
    let unseen = 0;

    function audio() {
      if (!audioCtx) audioCtx = new AudioContext();
      return audioCtx;
    }

    function chime() {
      if (!armed) return;
      const ctx = audio();
      if (ctx.state === "suspended") ctx.resume();
      const now = ctx.currentTime;
      [523.25, 659.25, 783.99].forEach((freq, i) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = "sine";
        osc.frequency.value = freq;
        const start = now + i * 0.11;
        gain.gain.setValueAtTime(0.0001, start);
        gain.gain.exponentialRampToValueAtTime(0.16, start + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, start + 0.38);
        osc.connect(gain).connect(ctx.destination);
        osc.start(start);
        osc.stop(start + 0.4);
      });
    }

    function arm() {
      armed = true;
      const ctx = audio();
      if (ctx.state === "suspended") ctx.resume();
      if (soundBtn) {
        soundBtn.textContent = "Alerts on";
        soundBtn.classList.add("is-on");
      }
      if ("Notification" in window && Notification.permission === "default") {
        Notification.requestPermission();
      }
    }

    if (soundBtn) {
      soundBtn.addEventListener("click", () => {
        arm();
        chime();
      });
    }

    function money(n) {
      return "₦" + Math.round(Number(n) || 0).toLocaleString("en-NG");
    }

    function show(note) {
      unseen += 1;
      if (badge) {
        badge.hidden = false;
        badge.textContent = String(unseen);
      }
      document.title = "New order " + note.reference;

      let box = document.querySelector("[data-order-alert]");
      if (!box) {
        box = document.createElement("div");
        box.className = "admin-order-alert";
        box.setAttribute("data-order-alert", "");
        box.setAttribute("role", "status");
        document.body.appendChild(box);
      }
      const who = note.name ? note.name : "A customer";
      box.innerHTML =
        "<p><strong>New order " + escapeText(note.reference) + "</strong><br>" +
        escapeText(who) + " · " + money(note.total) + "</p>" +
        '<a href="/admin/orders/' + encodeURIComponent(note.reference) + '">Open order</a>' +
        '<button type="button" data-order-dismiss>Dismiss</button>';
      const dismiss = box.querySelector("[data-order-dismiss]");
      if (dismiss) dismiss.addEventListener("click", () => box.remove());

      chime();
      if (document.hidden && "Notification" in window && Notification.permission === "granted") {
        const n = new Notification("New order " + note.reference, {
          body: who + " placed an order · " + money(note.total),
        });
        n.onclick = () => {
          window.focus();
          window.location.href = "/admin/orders/" + encodeURIComponent(note.reference);
        };
      }
    }

    if (ordersLink) {
      ordersLink.addEventListener("click", () => {
        unseen = 0;
        if (badge) badge.hidden = true;
      });
    }

    const stream = new EventSource("/admin/orders/live");
    stream.addEventListener("order", (event) => {
      try {
        show(JSON.parse(event.data));
      } catch (_) { /* ignore a bad event */ }
    });
  }

  function escapeText(value) {
    return String(value || "").replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;",
      "<": "&lt;",
      ">": "&gt;",
      '"': "&quot;",
      "'": "&#39;",
    }[ch]));
  }
})();
