(() => {
  const productSearch = document.querySelector("[data-product-search-form]");
  if (productSearch) {
    const results = document.getElementById("admin-products-body");
    const loading = document.getElementById("admin-products-loading");
    const errorMessage = document.getElementById("admin-products-search-error");
    let timer;
    let controller;
    let version = 0;
    const search = (immediate = false) => {
      clearTimeout(timer);
      controller?.abort();
      const requestVersion = ++version;
      const url = new URL(productSearch.action);
      url.search = new URLSearchParams(new FormData(productSearch)).toString();
      loading.hidden = false;
      errorMessage.hidden = true;
      results.setAttribute("aria-busy", "true");
      timer = setTimeout(async () => {
        controller = new AbortController();
        try {
          const response = await fetch(url, { headers: { "HX-Request": "true" }, signal: controller.signal });
          if (!response.ok) throw new Error("Search failed");
          const html = await response.text();
          if (requestVersion !== version) return;
          results.innerHTML = html;
          window.htmx?.process(results);
          const count = results.querySelector("[data-result-count]")?.dataset.resultCount;
          if (count !== undefined) document.getElementById("admin-products-total").textContent = count;
          history.replaceState(history.state, "", url);
        } catch (error) {
          if (error.name !== "AbortError" && requestVersion === version) {
            errorMessage.textContent = "Search couldn’t load. Please try again or reload the page.";
            errorMessage.hidden = false;
          }
        } finally {
          if (requestVersion === version) {
            loading.hidden = true;
            results.removeAttribute("aria-busy");
          }
        }
      }, immediate ? 0 : 300);
    };
    productSearch.addEventListener("input", (event) => { if (!event.isComposing) search(); });
    productSearch.addEventListener("compositionend", () => search());
    productSearch.addEventListener("change", () => search(true));
    productSearch.addEventListener("search", () => search(true));
    productSearch.addEventListener("submit", (event) => { event.preventDefault(); search(true); });
  }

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

  const customCategory = document.querySelector("[data-new-category]");
  const categorySelect = document.querySelector("[data-category-select]");
  const groupField = document.querySelector("[data-category-group]");
  const groupSelect = document.querySelector("[data-category-group-select]");

  const normalizeCategory = (value) =>
    value.trim().toUpperCase().replace(/[\s-]+/g, "_").replace(/_+/g, "_").replace(/^_|_$/g, "");

  const builtinCategory = (token) =>
    categorySelect && [...categorySelect.options].some((o) => o.value === token) ? token : "";

  const syncCustomCategory = () => {
    const token = normalizeCategory(customCategory?.value || "");
    if (categorySelect) categorySelect.required = !token;
    if (!token) {
      if (groupField) groupField.hidden = true;
      if (groupSelect) {
        groupSelect.disabled = true;
        groupSelect.required = false;
        groupSelect.value = "";
      }
      return;
    }
    // Typing an existing category name (PETS PERFUME) behaves like choosing it
    // from the list, so its size/volume/flavour sections stay in sync.
    const builtin = builtinCategory(token);
    if (builtin) {
      if (categorySelect && categorySelect.value !== builtin) {
        categorySelect.value = builtin;
        categorySelect.dispatchEvent(new Event("change"));
      }
      if (groupField) groupField.hidden = true;
      if (groupSelect) {
        groupSelect.disabled = true;
        groupSelect.required = false;
        groupSelect.value = "";
      }
      return;
    }
    if (groupField) groupField.hidden = false;
    if (groupSelect) {
      groupSelect.disabled = false;
      groupSelect.required = true;
    }
    // A brand-new category has no built-in variants. Move the hidden category
    // dropdown to a plain option so size/weight/can/volume fields do not block
    // the save with values the server would ignore.
    if (categorySelect) {
      const plain = [...categorySelect.options].find(
        (o) =>
          o.dataset.sizeOptions === "false" &&
          o.dataset.weightOptions === "false" &&
          o.dataset.canOptions === "false" &&
          o.dataset.volumeOptions === "false"
      );
      if (plain && categorySelect.value !== plain.value) {
        categorySelect.value = plain.value;
        categorySelect.dispatchEvent(new Event("change"));
      }
    }
  };

  customCategory?.addEventListener("input", syncCustomCategory);
  syncCustomCategory();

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
    const optionData = () => category?.selectedOptions[0]?.dataset || {};
    const supportsSizes = () => optionData().sizeOptions === "true";
    const requiresSizes = () => optionData().sizeRequired === "true";
    const accessorySizing = () => optionData().sizeKind === "accessory";
    const volumeSection = document.querySelector("[data-volume-section]");
    const volumeInput = document.querySelector("[data-volume-input]");
    const supportsWeights = () => optionData().weightOptions === "true";
    const supportsCans = () => optionData().canOptions === "true";
    const supportsVolume = () => optionData().volumeOptions === "true";
    const sizesSection = variants.querySelector('[data-variant-section="sizes"]');
    const weightSection = variants.querySelector('[data-variant-section="weight"]');
    const cansSection = variants.querySelector('[data-variant-section="cans"]');
    const flavorsSection = variants.querySelector('[data-variant-section="flavors"]');
    const colorsSection = variants.querySelector('[data-variant-section="colors"]');
    const baseFields = document.querySelector("[data-base-fields]");
    const unitPriceField = document.querySelector("[data-unit-price-field]");
    const stockField = document.querySelector("[data-stock-field]");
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

    function naira(n) {
      const v = Math.round(Number(n) || 0);
      const neg = v < 0;
      const s = String(Math.abs(v));
      let out = "₦";
      for (let i = 0; i < s.length; i++) {
        if (i > 0 && (s.length - i) % 3 === 0) out += ",";
        out += s[i];
      }
      return neg ? "-" + out : out;
    }

    function syncPerCan() {
      cansSection?.querySelectorAll(".admin-variant-row").forEach((row) => {
        const el = row.querySelector("[data-per-can]");
        if (!el) return;
        const cans = parseInt(row.querySelector('[name="pack_cans"]')?.value, 10);
        const price = parseFloat(row.querySelector('[name="pack_price"]')?.value);
        if (!cans || cans < 1 || Number.isNaN(price) || price < 0) {
          el.textContent = "Price per can shows here";
          return;
        }
        el.textContent = naira(price / cans) + " / can";
      });
    }

    function syncSizeCopy() {
      const accessory = accessorySizing();
      const legend = sizesSection?.querySelector("[data-size-legend]");
      const hint = sizesSection?.querySelector("[data-size-hint]");
      const empty = sizesSection?.querySelector('[data-variant-empty="sizes"]');
      if (legend) legend.textContent = accessory ? "Sizes (optional)" : "Product sizes";
      if (hint) {
        hint.textContent = accessory
          ? "Add options only when this item comes in more than one size. Use millimetres for chains (3 mm, 4 mm) or clothing sizes (M, L, XL). Each option has its own price and stock. Leave this empty for one-size items."
          : "Add each size with its own price and stock. Customers choose a size before adding to cart.";
      }
      if (empty && !sizesSection.querySelector(".admin-variant-row")) {
        empty.textContent = requiresSizes() ? "Add at least one size." : "No sizes yet — the unit price above is used.";
      }
      const placeholder = accessory ? "e.g. 3 mm or XL" : "e.g. Medium · 90 × 60 cm";
      sizesSection?.querySelectorAll('[name="size_label"]').forEach((input) => {
        input.placeholder = placeholder;
      });
      const templateInput = variants.querySelector('[data-variant-template="sizes"] [name="size_label"]');
      if (templateInput) templateInput.placeholder = placeholder;
    }

    function syncFields() {
      const canned = supportsCans();
      const hasSizeRows = supportsSizes() && sizesSection.querySelectorAll(".admin-variant-row").length > 0;
      const hasWeights = supportsWeights() && weightSection.querySelectorAll(".admin-variant-row").length > 0;
      const derivedPrice = hasWeights || hasSizeRows;
      if (baseFields) baseFields.hidden = hasSizeRows;
      showSection(unitPriceField, !derivedPrice);
      showSection(stockField, !hasSizeRows);
      if (priceLabel) priceLabel.textContent = canned ? "Single can price (₦)" : "Price per unit (₦)";
      if (priceHint) {
        priceHint.hidden = derivedPrice;
        priceHint.textContent = canned ? "The price of one can. Add optional multi-can packs below." : "The price customers pay for one unit.";
      }
      if (quantityLabel) quantityLabel.textContent = canned ? "Total stock (cans)" : hasWeights ? "Total stock (kg)" : "Quantity in stock";
      if (stockInput) {
        stockInput.step = hasWeights ? "0.001" : "1";
        stockInput.inputMode = hasWeights ? "decimal" : "numeric";
      }
      if (stockHint) {
        stockHint.hidden = hasSizeRows;
        stockHint.textContent = canned
          ? "Enter the total number of cans in stock, e.g. 24 for four 6-can packs."
          : hasWeights
            ? "Enter the total kg available, e.g. 30 kg. All pack sizes use this stock."
            : "Enter how many units you have in stock.";
      }
      syncPerCan();
    }

    function syncCategory() {
      const canned = supportsCans();
      const hasSizes = supportsSizes();
      const hasVolume = supportsVolume();
      showSection(volumeSection, hasVolume);
      if (volumeInput) volumeInput.required = hasVolume;
      showSection(weightSection, supportsWeights());
      showSection(cansSection, canned);
      showSection(flavorsSection, canned);
      showSection(colorsSection, accessorySizing());
      showSection(sizesSection, hasSizes);
      if (hasSizes && requiresSizes() && !sizesSection.querySelector(".admin-variant-row")) {
        sizesSection.querySelector('[data-variant-rows="sizes"]').appendChild(variants.querySelector('[data-variant-template="sizes"]').content.firstElementChild.cloneNode(true));
      }
      syncSizeCopy();
      updateEmpty();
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
      syncFields();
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
