package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pipthablack/dilionpet/internal/models"
	"github.com/pipthablack/dilionpet/internal/services"
)

func (h *Handlers) AdminPuppies(w http.ResponseWriter, r *http.Request) {
	puppies, err := h.Puppies.ListAdmin(r.Context())
	if err != nil {
		h.Logger.Error("admin puppies", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	kicker, title, emph, lede := h.puppiesBanner(r)
	h.adminRender(w, r, "admin-puppies.html", adminData{
		Title:               "Puppies — Admin",
		Active:              "puppies",
		Puppies:             puppies,
		Total:               len(puppies),
		Flash:               r.URL.Query().Get("flash"),
		PuppiesBannerKicker: kicker,
		PuppiesBannerTitle:  title,
		PuppiesBannerEmph:   emph,
		PuppiesBannerLede:   lede,
	})
}

func (h *Handlers) AdminPuppyNew(w http.ResponseWriter, r *http.Request) {
	h.adminRender(w, r, "admin-puppy-form.html", adminData{
		Title:  "New puppy — Admin",
		Active: "puppies",
		Puppy: &models.Puppy{
			Status:         models.PuppyAvailable,
			AvailableCount: 1,
		},
	})
}

func (h *Handlers) AdminPuppyCreate(w http.ResponseWriter, r *http.Request) {
	in, errMsg := parsePuppyForm(h, r)
	if errMsg != "" {
		h.adminRender(w, r, "admin-puppy-form.html", adminData{
			Title:  "New puppy — Admin",
			Active: "puppies",
			Puppy:  puppyFromInput(in),
			Error:  errMsg,
		})
		return
	}
	p, err := h.Puppies.Create(r.Context(), in)
	if err != nil {
		h.adminRender(w, r, "admin-puppy-form.html", adminData{
			Title:  "New puppy — Admin",
			Active: "puppies",
			Puppy:  puppyFromInput(in),
			Error:  productSaveError(err),
		})
		return
	}
	http.Redirect(w, r, "/admin/puppies?flash="+url.QueryEscape("Created "+p.DisplayName()), http.StatusSeeOther)
}

func (h *Handlers) AdminPuppyEdit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.Puppies.GetByID(r.Context(), id)
	if err != nil || p == nil {
		http.NotFound(w, r)
		return
	}
	images, err := h.Puppies.Images(r.Context(), id)
	if err != nil {
		h.Logger.Error("admin puppy images", "err", err)
	} else {
		p.Images = images
	}
	h.adminRender(w, r, "admin-puppy-form.html", adminData{
		Title:  "Edit puppy — Admin",
		Active: "puppies",
		Puppy:  p,
	})
}

func (h *Handlers) AdminPuppyUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	in, errMsg := parsePuppyForm(h, r)
	if errMsg != "" {
		h.adminRender(w, r, "admin-puppy-form.html", adminData{
			Title:  "Edit puppy — Admin",
			Active: "puppies",
			Puppy:  h.puppyFormSnapshot(r.Context(), id, in),
			Error:  errMsg,
		})
		return
	}
	p, err := h.Puppies.Update(r.Context(), id, in)
	if err != nil {
		h.adminRender(w, r, "admin-puppy-form.html", adminData{
			Title:  "Edit puppy — Admin",
			Active: "puppies",
			Puppy:  h.puppyFormSnapshot(r.Context(), id, in),
			Error:  productSaveError(err),
		})
		return
	}
	if p == nil {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/admin/puppies?flash="+url.QueryEscape("Updated "+p.DisplayName()), http.StatusSeeOther)
}

func (h *Handlers) AdminPuppyDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.Puppies.Delete(r.Context(), id); err != nil {
		h.Logger.Error("admin delete puppy", "err", err)
		http.Redirect(w, r, "/admin/puppies?flash="+url.QueryEscape("Delete failed."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/puppies?flash="+url.QueryEscape("Puppy profile deleted."), http.StatusSeeOther)
}

// AdminPuppyBannerUpdate saves the puppies page banner wording.
func (h *Handlers) AdminPuppyBannerUpdate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	updates := map[string]string{
		"puppies_banner_kicker": strings.TrimSpace(r.FormValue("banner_kicker")),
		"puppies_banner_title":  strings.TrimSpace(r.FormValue("banner_title")),
		"puppies_banner_emph":   strings.TrimSpace(r.FormValue("banner_emph")),
		"puppies_banner_lede":   strings.TrimSpace(r.FormValue("banner_lede")),
	}
	for key, value := range updates {
		if err := h.Settings.Set(r.Context(), key, value); err != nil {
			h.Logger.Error("save puppies banner", "err", err)
			http.Redirect(w, r, "/admin/puppies?flash="+url.QueryEscape("Could not save banner text."), http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/admin/puppies?flash="+url.QueryEscape("Puppies page banner updated."), http.StatusSeeOther)
}

func parsePuppyForm(h *Handlers, r *http.Request) (services.PuppyInput, string) {
	if err := r.ParseMultipartForm(10 * maxUploadBytes); err != nil {
		if err2 := r.ParseForm(); err2 != nil {
			return services.PuppyInput{}, "bad form"
		}
	}

	var images []services.ProductImageInput
	for _, id := range r.Form["keep_image"] {
		id = strings.TrimSpace(id)
		if id != "" {
			images = append(images, services.ProductImageInput{ExistingID: id})
		}
	}
	if r.MultipartForm != nil {
		for _, fh := range r.MultipartForm.File["images"] {
			saved, upErr := h.saveProductImage(fh)
			if upErr != nil {
				return services.PuppyInput{}, upErr.Error()
			}
			images = append(images, services.ProductImageInput{
				Data:      saved.Data,
				MIME:      saved.MIME,
				URL:       saved.URL,
				WebData:   saved.WebData,
				WebMIME:   saved.WebMIME,
				ThumbData: saved.ThumbData,
				ThumbMIME: saved.ThumbMIME,
			})
		}
	}

	price, priceErr := strconv.ParseFloat(strings.TrimSpace(r.FormValue("price")), 64)
	if priceErr != nil {
		price = 0
	}
	available := 0
	if raw := strings.TrimSpace(r.FormValue("available_count")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return services.PuppyInput{}, "available count must be a whole number of 0 or more"
		}
		available = n
	}

	status := models.PuppyStatus(strings.TrimSpace(r.FormValue("status")))
	if status == "" {
		status = models.PuppyAvailable
	}

	return services.PuppyInput{
		Name:           strings.TrimSpace(r.FormValue("name")),
		Breed:          strings.TrimSpace(r.FormValue("breed")),
		Gender:         strings.TrimSpace(r.FormValue("gender")),
		AgeLabel:       strings.TrimSpace(r.FormValue("age_label")),
		Price:          price,
		AvailableCount: available,
		Description:    strings.TrimSpace(r.FormValue("description")),
		SireDetails:    strings.TrimSpace(r.FormValue("sire_details")),
		DamDetails:     strings.TrimSpace(r.FormValue("dam_details")),
		Status:         status,
		Featured:       r.FormValue("featured") == "1" || r.FormValue("featured") == "on",
		Images:         images,
	}, ""
}

func puppyFromInput(in services.PuppyInput) *models.Puppy {
	return &models.Puppy{
		Name:           in.Name,
		Breed:          in.Breed,
		Gender:         in.Gender,
		AgeLabel:       in.AgeLabel,
		Price:          in.Price,
		AvailableCount: in.AvailableCount,
		Description:    in.Description,
		SireDetails:    in.SireDetails,
		DamDetails:     in.DamDetails,
		Status:         in.Status,
		Featured:       in.Featured,
	}
}

func (h *Handlers) puppyFormSnapshot(ctx context.Context, id string, in services.PuppyInput) *models.Puppy {
	p := puppyFromInput(in)
	p.ID = id
	if cur, err := h.Puppies.GetByID(ctx, id); err == nil && cur != nil {
		if images, ierr := h.Puppies.Images(ctx, id); ierr == nil {
			p.Images = images
		}
	}
	return p
}
