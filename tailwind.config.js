const colors = require('tailwindcss/colors')

// Builds static/assets/css/app.dist.css for the server-rendered pages (landing, login,
// sign-up, password reset, imprint, setup). The app in frontend/ has its own build.
module.exports = {
    theme: {
        darkMode: 'class',
        extend: {
            colors: {
                green: colors.emerald,
                background: 'rgb(var(--background) / <alpha-value>)',
                card: 'rgb(var(--card) / <alpha-value>)',
                muted: 'rgb(var(--muted) / <alpha-value>)',
                secondary: 'rgb(var(--secondary) / <alpha-value>)',
                primary: 'rgb(var(--primary) / <alpha-value>)',
                foreground: 'rgb(var(--foreground) / <alpha-value>)',
                focused: 'rgb(var(--focused) / <alpha-value>)',
                accent: 'rgb(var(--accent) / <alpha-value>)',
                danger: 'rgb(var(--danger) / <alpha-value>)',
                up: 'rgb(var(--up) / <alpha-value>)',
            },
            width: {
                '16': '4rem',
            }
        }
    },
    content: [
        './views/*.tpl.html',
    ],
    safelist: [
        // newsbox-{{ .Newsbox.Type }} on the landing page
        'newsbox-default',
        'newsbox-warning',
        'newsbox-danger',
    ]
}
