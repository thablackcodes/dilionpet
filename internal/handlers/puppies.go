package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pipthablack/dilionpet/internal/models"
)

const (
	defaultPuppiesBannerKicker = "From our kennel to your home"
	defaultPuppiesBannerTitle  = "Puppies"
	defaultPuppiesBannerEmph   = "for sale"
	defaultPuppiesBannerLede   = "Meet the pups looking for homes. Every profile shows breed, parents, photos and how many are still available — message us on WhatsApp to ask about one."
)

// puppiesBanner returns the admin-editable banner wording for the puppies
// page, falling back to the defaults when nothing (or only whitespace) is
// stored.
func (h *Handlers) puppiesBanner(r *http.Request) (kicker, title, emph, lede string) {
	kicker, title, emph, lede = defaultPuppiesBannerKicker, defaultPuppiesBannerTitle, defaultPuppiesBannerEmph, defaultPuppiesBannerLede
	if h.Settings == nil {
		return kicker, title, emph, lede
	}
	ctx := r.Context()
	get := func(key, fallback string) string {
		v, ok, err := h.Settings.Get(ctx, key)
		if err != nil || !ok || v == "" {
			return fallback
		}
		return v
	}
	return get("puppies_banner_kicker", kicker),
		get("puppies_banner_title", title),
		get("puppies_banner_emph", emph),
		get("puppies_banner_lede", lede)
}

// PuppiesPage lists the puppies currently for sale.
func (h *Handlers) PuppiesPage(w http.ResponseWriter, r *http.Request) {
	puppies, err := h.Puppies.ListPublic(r.Context())
	if err != nil {
		h.Logger.Error("puppies", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	available := 0
	for _, p := range puppies {
		if p.IsForSale() {
			available += p.AvailableCount
		}
	}
	kicker, title, emph, lede := h.puppiesBanner(r)
	h.render(w, r, "puppies.html", pageData{
		Title:               "Puppies for Sale — DPK Petstore",
		Description:         "Meet our puppies for sale in Ile-Ife, Osun State. Browse breeds, parents and photos, then message us on WhatsApp to ask about a pup.",
		ActiveNav:           "puppies",
		Puppies:             puppies,
		AvailablePupCount:   available,
		PuppiesBannerKicker: kicker,
		PuppiesBannerTitle:  title,
		PuppiesBannerEmph:   emph,
		PuppiesBannerLede:   lede,
	})
}

// PuppyDetail shows one puppy profile with photos, parents and litter notes.
func (h *Handlers) PuppyDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.Puppies.GetByID(r.Context(), id)
	if err != nil || p == nil || p.Status == models.PuppyHidden {
		http.NotFound(w, r)
		return
	}
	images, err := h.Puppies.Images(r.Context(), id)
	if err != nil {
		h.Logger.Error("puppy images", "err", err)
	} else {
		p.Images = images
	}
	base := h.baseURL(r)
	h.render(w, r, "puppy.html", pageData{
		Title:       p.DisplayName() + " — " + p.Breed + " Puppies | DPK Petstore",
		Description: "Meet our " + p.Breed + " puppies for sale in Ile-Ife. " + availableText(p),
		Canonical:   base + "/puppies/" + p.ID,
		ActiveNav:   "puppies",
		Puppy:       p,
	})
}

func availableText(p *models.Puppy) string {
	if p.IsForSale() {
		return "Ask us on WhatsApp about bringing one home."
	}
	return "Message us to join the waitlist for the next litter."
}

// PuppyPhoto serves an uploaded puppy photo, like ProductPhoto for products.
func (h *Handlers) PuppyPhoto(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	variant := r.URL.Query().Get("size")
	if variant != "thumb" {
		variant = ""
	}
	data, remoteURL, mime, err := h.Puppies.Image(r.Context(), id, variant)
	if err != nil || (len(data) == 0 && remoteURL == "") {
		http.NotFound(w, r)
		return
	}
	if len(data) == 0 {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.Redirect(w, r, remoteURL, http.StatusFound)
		return
	}
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	sizeLabel := variant
	if sizeLabel == "" {
		sizeLabel = "web"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", fmt.Sprintf(`"%s-%s-%d"`, id, sizeLabel, len(data)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
