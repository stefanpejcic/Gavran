# Branding

<!-- description: Put your own name, logo and accent colour on Gavran with four environment variables, readable in the light and dark themes. -->

Four variables put your own name, logo and colour on Gavran. All are optional.

| Variable | Example | Where it shows |
|---|---|---|
| `GAVRAN_BRAND_NAME` | `Example DB` | Browser tab title, and the login page when there is no logo. Up to 64 characters. |
| `GAVRAN_BRAND_LOGO` | `/etc/gavran/logo.svg` | In place of the raven and the name: on the login page and in the top bar. `.png`, `.jpg`, `.svg` or `.webp`, up to 512 KB. |
| `GAVRAN_BRAND_LOGO_DARK` | `/etc/gavran/logo-dark.svg` | In place of the logo on dark surfaces: the top bar, and every page in the dark theme. Same formats; needs `GAVRAN_BRAND_LOGO` too. |
| `GAVRAN_BRAND_ACCENT` | `#0f766e` | Buttons, links, highlights and the drawing of the server. Must be `#rrggbb`. |

The logo files are read once at startup, so mount them into the container read-only:

```yaml
services:
  gavran:
    image: ghcr.io/stefanpejcic/gavran:stable
    volumes:
      - ./logo.svg:/etc/gavran/logo.svg:ro
      - ./logo-dark.svg:/etc/gavran/logo-dark.svg:ro
    environment:
      GAVRAN_BRAND_NAME: "Example DB"
      GAVRAN_BRAND_LOGO: /etc/gavran/logo.svg
      GAVRAN_BRAND_LOGO_DARK: /etc/gavran/logo-dark.svg
      GAVRAN_BRAND_ACCENT: "#0f766e"
```

## Light and dark

The top bar and the menu are dark in both themes, so a logo with dark lettering needs some help there:

- With `GAVRAN_BRAND_LOGO_DARK`, Gavran shows that file on dark surfaces. Use a version with light lettering.
- Without it, the logo sits on a small white plate on dark surfaces, so it stays readable as it is.
- If one logo reads well on both, set both variables to the same file and there is no plate.

The accent colour is used as you give it wherever it can be seen. When it is too dark for a dark surface or too light for a light one, Gavran shows a lighter or darker shade of it there. Button text turns black or white, whichever reads better.

## Tips

- A wide logo with a transparent background works best; SVG stays sharp at every size.
- To change a logo, replace the file and restart the container.
