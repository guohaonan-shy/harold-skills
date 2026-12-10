---
name: acme-web
description: Minimal design system fixture for brand-blue contrast rule coverage check.
colors:
  primary: "#137fec"
  primary-text: "#0f6fd1"
  primary-foreground: "#ffffff"
  primary-subtle: "#eff6fe"
  page: "#f6f7f8"
---

# DESIGN.md

## Colors

**Floor — text contrast >= 4.5:1, measured from the real DOM.**

- Body links and body-size blue text on white (`#ffffff`), `{colors.page}` (`#f6f7f8`), and `{colors.primary-subtle}` (`#eff6fe`) must use `{colors.primary-text}` (`#0f6fd1`: 4.98:1 on white, 4.76:1 on page, 4.58:1 on primary-subtle), never `{colors.primary}` (`#137fec`, only 3.98:1 on white).
- `{colors.primary}` (`#137fec`) is reserved for fills, rings, and CTA gradients where it is not body text; as text it is only allowed at WCAG large-text sizes (`>= 18.66px` bold or `>= 24px` regular, where the contrast floor is 3:1).
- Contrast is not enforced by static lint; verify in the real DOM with `getComputedStyle` before shipping blue text.
