package agent

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
)

// picture takes a screenshot of what the user agreed to share. While the page
// embeds a site that is not shared, every frame from another origin is painted over.
func (a *Agent) picture(ctx context.Context, t Tab) (img []byte, sites []string, hidden bool, err error) {
	b := a.Browser
	type covers struct {
		Rects [][4]float64 `json:"rects"`
		Top   int          `json:"top"`
	}
	type found struct {
		Text   string       `json:"text"`
		Before string       `json:"before"`
		Rects  [][4]float64 `json:"rects"`
	}
	var private [][4]float64
	look4 := func(frame int) (out [][4]float64, err error) {
		var l []found
		err = b.Call(ctx, t.ID, frame, "personal", map[string]any{}, &l)
		for _, f := range l {
			for _, p := range personal(f.Before + f.Text) {
				if p.to > len(f.Before) {
					out = append(out, f.Rects...)
					break
				}
			}
		}
		return
	}
	sites = nonEmpty(a.tag(t, t.URL))
	look := func() (c covers, hide bool, err error) {
		frames := a.frames(ctx, t)
		hide = len(frames) < len(b.Frames(ctx, t.ID)) // one did not say what it is
		if a.Settings().HidePersonal {
			own, err := look4(0)
			if err != nil {
				return c, hide, err
			}
			private = append(private, own...)
			for _, f := range frames { // where in the picture is unknown here, so the whole frame goes
				if in, err := look4(f.id); err != nil || len(in) > 0 {
					hide = true
				}
			}
		}
		direct := 0
		for _, f := range frames {
			hide = hide || !f.shared
			if f.Direct {
				direct++
			}
		}
		if err = b.Call(ctx, t.ID, 0, "covers", map[string]any{}, &c); err == nil && hide && direct > c.Top {
			err = errors.New("part of this page is from a site that is not shared with you and cannot be left out of a picture; use read_page")
		}
		if !hide {
			for _, f := range frames {
				sites = append(sites, nonEmpty(f.site)...)
			}
		}
		return
	}
	before, h1, err := look()
	if err != nil {
		return nil, nil, false, err
	}
	if img, err = b.Screenshot(ctx, t.ID); err != nil {
		return nil, nil, false, err
	}
	after, h2, err := look() // the page may have moved while the picture was taken
	if err != nil {
		return nil, nil, false, err
	}
	if h1 || h2 {
		private = append(append(private, before.Rects...), after.Rects...)
	}
	img, err = paint(img, private)
	return img, sites, len(private) > 0, err
}

func paint(data []byte, rects [][4]float64) ([]byte, error) {
	if len(rects) == 0 {
		return data, nil
	}
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, src.Bounds().Min, draw.Src)
	for _, r := range rects {
		const edge = 2 // JPEG smears across pixels
		box := image.Rect(int(math.Floor(r[0]))-edge, int(math.Floor(r[1]))-edge, int(math.Ceil(r[0]+r[2]))+edge, int(math.Ceil(r[1]+r[3]))+edge)
		draw.Draw(out, box.Intersect(out.Bounds()), image.NewUniform(color.Gray{150}), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, out, &jpeg.Options{Quality: 70})
	return b.Bytes(), err
}
