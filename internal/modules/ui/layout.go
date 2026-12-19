package ui

// PreferredSize returns the desired (width, height) of widget w.
func PreferredSize(w *Widget) (int, int) {
	if w == nil {
		return 0, 0
	}

	var pw, ph int
	switch w.Kind {
	case KindLabel:
		pw, ph = 120, 22
	case KindButton:
		pw, ph = 100, 30
	case KindInput:
		pw, ph = 160, 26
	case KindTextarea:
		pw, ph = 200, 100
	case KindCheckbox:
		pw, ph = 140, 24
	case KindSlider:
		pw, ph = 160, 30
	case KindProgress:
		pw, ph = 160, 22
	case KindDropdown:
		pw, ph = 160, 26
	case KindListbox:
		pw, ph = 160, 100
	case KindCanvas:
		pw, ph = 200, 150
	case KindSeparator:
		if w.Orientation == "vertical" {
			pw, ph = 2, 24
		} else {
			pw, ph = 24, 2
		}
	case KindSpacer:
		pw, ph = 8, 8
	case KindVBox:
		visible := 0
		maxW, sumH := 0, 0
		for _, ch := range w.Children {
			if !ch.Visible {
				continue
			}
			cw, chh := PreferredSize(ch)
			if cw > maxW {
				maxW = cw
			}
			sumH += chh
			visible++
		}
		if visible > 1 {
			sumH += (visible - 1) * w.Spacing
		}
		pw = maxW + 2*w.Padding
		ph = sumH + 2*w.Padding
	case KindHBox:
		visible := 0
		sumW, maxH := 0, 0
		for _, ch := range w.Children {
			if !ch.Visible {
				continue
			}
			cw, chh := PreferredSize(ch)
			sumW += cw
			if chh > maxH {
				maxH = chh
			}
			visible++
		}
		if visible > 1 {
			sumW += (visible - 1) * w.Spacing
		}
		pw = sumW + 2*w.Padding
		ph = maxH + 2*w.Padding
	}

	if w.Width > 0 {
		pw = w.Width
	}
	if w.Height > 0 {
		ph = w.Height
	}
	if w.MinWidth > 0 && pw < w.MinWidth {
		pw = w.MinWidth
	}
	if w.MinHeight > 0 && ph < w.MinHeight {
		ph = w.MinHeight
	}
	return pw, ph
}

// ComputeLayout computes bounds recursively for root and all visible descendants.
func ComputeLayout(root *Widget, x, y, w, h int) {
	if root == nil {
		return
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	root.Bounds = Rect{X: x, Y: y, W: w, H: h}

	if root.Kind == KindCanvas && root.Canvas != nil {
		cw, ch := w, h
		if cw < 1 {
			cw = 1
		}
		if ch < 1 {
			ch = 1
		}
		if root.Canvas.Width() != cw || root.Canvas.Height() != ch {
			root.Canvas.Resize(cw, ch)
			root.Dirty = true
		}
		return
	}

	if !isContainer(root.Kind) {
		return
	}

	innerX := x + root.Padding
	innerY := y + root.Padding
	innerW := w - 2*root.Padding
	innerH := h - 2*root.Padding
	if innerW < 0 {
		innerW = 0
	}
	if innerH < 0 {
		innerH = 0
	}

	var visible []*Widget
	for _, ch := range root.Children {
		if ch.Visible {
			visible = append(visible, ch)
		}
	}
	n := len(visible)
	if n == 0 {
		return
	}

	totalSpacing := (n - 1) * root.Spacing

	if root.Kind == KindVBox {
		fixedH := 0
		totalFlex := 0.0
		for _, ch := range visible {
			if ch.Flex > 0 {
				totalFlex += ch.Flex
			} else {
				_, ph := PreferredSize(ch)
				fixedH += ph
			}
		}
		remH := innerH - fixedH - totalSpacing
		if remH < 0 {
			remH = 0
		}

		curY := innerY
		for _, ch := range visible {
			pw, ph := PreferredSize(ch)
			chH := ph
			if ch.Flex > 0 && totalFlex > 0 {
				chH = int(float64(remH) * (ch.Flex / totalFlex))
				if ch.MinHeight > 0 && chH < ch.MinHeight {
					chH = ch.MinHeight
				}
			}
			chX, chW := innerX, innerW
			align := ch.Align
			if align == "" {
				align = root.Align
			}
			switch align {
			case "start":
				if pw < innerW {
					chW = pw
				}
			case "center":
				if pw < innerW {
					chW = pw
					chX = innerX + (innerW-chW)/2
				}
			case "end":
				if pw < innerW {
					chW = pw
					chX = innerX + (innerW - chW)
				}
			}
			ComputeLayout(ch, chX, curY, chW, chH)
			curY += chH + root.Spacing
		}
		return
	}

	// KindHBox
	fixedW := 0
	totalFlex := 0.0
	for _, ch := range visible {
		if ch.Flex > 0 {
			totalFlex += ch.Flex
		} else {
			pw, _ := PreferredSize(ch)
			fixedW += pw
		}
	}
	remW := innerW - fixedW - totalSpacing
	if remW < 0 {
		remW = 0
	}

	curX := innerX
	for _, ch := range visible {
		pw, ph := PreferredSize(ch)
		chW := pw
		if ch.Flex > 0 && totalFlex > 0 {
			chW = int(float64(remW) * (ch.Flex / totalFlex))
			if ch.MinWidth > 0 && chW < ch.MinWidth {
				chW = ch.MinWidth
			}
		}
		chY, chH := innerY, innerH
		align := ch.Align
		if align == "" {
			align = root.Align
		}
		switch align {
		case "start":
			if ph < innerH {
				chH = ph
			}
		case "center":
			if ph < innerH {
				chH = ph
				chY = innerY + (innerH-chH)/2
			}
		case "end":
			if ph < innerH {
				chH = ph
				chY = innerY + (innerH - chH)
			}
		}
		ComputeLayout(ch, curX, chY, chW, chH)
		curX += chW + root.Spacing
	}
}
