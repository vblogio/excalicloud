# Migration d'Excalicloud vers vBlogLib v0.4.1

Branche `vbloglib-v0.4.1`. Référence : tag `v0.4.1` de vLab-BZH/vBlogLib (lu en lecture seule).

## 1. Inventaire : code de l'app, remplaçant vBlogLib, écart

| Code d'Excalicloud | Remplaçant vBlogLib | Écart |
|---|---|---|
| `internal/auth` (OIDC, sessions JWT, middleware, `auth.Me`) | `auth` + `boot.Open` | Excalicloud n'a **pas de comptes locaux** : `local` = Basic à compte unique (`AUTH_USER`/`AUTH_PASSWORD`), ou rien du tout. La lib apporte de vrais comptes (`.accounts.json`), l'écran de connexion et le premier administrateur. |
| `basicAuth` de `cmd/server` | aucun | Basic disparaît : scripts à passer en jeton Bearer. |
| `GET /api/me` maison (`mode`, `user{sub,name,email,admin}`, `id`, `logout`) | `stdapi` (`Me` : `admin` au premier niveau, `user.id`, `user.role`, `user.provider`) | `id` (dossier de l'espace personnel) = `user.id` de la lib. |
| `userID()` : e-mail OIDC nettoyé, sinon `sub-<sub>`, sinon `local` | `stdapi.UserID` : nom d'utilisateur local, e-mail nettoyé, sinon `oidc.<sub>`, `local` en mode `none` | Identique pour un compte OIDC avec e-mail. Différent pour Basic (`local`) et OIDC sans e-mail (`sub-…`) : voir D2, D3. |
| `internal/tokens` (préfixe `exc_`, `.tokens.json`) | `tokens` via `st.TokenServer` | Même format de fichier. `boot.Config{TokenPrefix: "exc"}` garde les jetons émis. `Resolve` exige désormais un compte actif. |
| `internal/mcp` (protocole + 5 outils) | `mcp.Server` + `Add(mcp.Tool)` | L'app ne garde que ses 5 outils (mêmes noms, mêmes schémas). Le lien vers un schéma a besoin de l'origine de la requête, absente du `ctx` des outils : petit enrobage côté app. |
| `/api/settings` titre, `/api/logo` (GET/PUT/DELETE), `.settings.json`, `.logo.png` | `stdapi.Settings` (onglet Général, `/api/admin/settings`, `/api/logo`) | Collision de `/api/logo` : la route de l'app disparaît. Titre et logo repris une fois au démarrage (D4). `/api/settings` garde canal Excalidraw, poubelle, tri. |
| `ApiAccess.tsx`, onglet « API et MCP » | onglet Jetons d'API (`standardTabs({ tokens })`) | Exemple curl et URL MCP conservés via `tokens.example`/`mcpPath`. |
| `securityHeaders`, `logRequests`, `statusWriter` | `web.Chain` via `Stack.Handler` | Nouveau : contrôle d'origine des écritures (CSRF). `X-Robots-Tag` passe de `/s/` seul à toutes les réponses. `LogPath` masque le jeton de `/s/<jeton>` et `/api/public/<jeton>` (aujourd'hui journalisé en clair). |
| `env`, `fields`, `commaList`, `oidcConfig`, `OIDC_CLIENT_SECRET_FILE`, `authenticate` | `boot.Load`, `boot.Open` | `_FILE` en plus pour `SESSION_SECRET`, `ADMIN_PASSWORD`. |
| `spa()` sans CSP | `web.SPA(dist, st.Index(nil, csp))` | Nouvelle CSP à nonce sur la page (D8). Le script `EXCALIDRAW_ASSET_PATH` de `index.html` reçoit le nonce. |
| `public()` (sonde, `/s/`, `/api/public/`, OAuth, fichiers du build) | `boot.DefaultPublic` + chemins de l'app | Garder `/s/`, `/api/public/` et les fichiers du build (page de partage sans session, y compris en OIDC seul). |
| Front : `<header>` d'App.tsx, `UserMenu.tsx`, `ActionMenu.tsx`, `icons.tsx`, `papicons.ts`, `SettingsDialog.tsx` (onglets), CSS `.topbar`, `.brand`, `.user-btn`, `.menu-popup`… | `TopBar`, `UserMenu`, `ActionMenu`, icônes, `SettingsDialog` + `standardTabs`, `LoginScreen`, `useTheme`, `themeBootstrap` | Chemin du dossier dans `center`, boutons Enregistrer/Historique/Partager/Fermer dans `actions`, nouvelle version d'Excalidraw en `status`, logo = Accueil (`onHome`). |

**Reste propre à l'app** : `internal/storage` (arborescence, espaces, favoris, historique, partage, poubelle, vignettes, recherche), `internal/api` (routes métier), `internal/update` (suit `@excalidraw/excalidraw`, non générique), outils MCP et `scene.go`, `healthcheck`, `MAX_BODY_MB`, `HISTORY_*`, `SHARE_SECRET`, `UPDATE_*`. Front : Explorateur, dialogues métier, `folderIcons.tsx` (utilise des tracés Papicons que la lib n'exporte pas), page de partage.

## 2. Décisions qui changent un comportement visible (recommandation en gras)

- **D1. Mode sans authentification.** Aujourd'hui `AUTH_MODE=local` sans `AUTH_USER` = instance ouverte. Avec la lib, `local` = comptes locaux et écran de connexion ; l'instance ouverte devient `AUTH_MODE=none`. **Suivre la lib**, avertissement au démarrage et note dans la PR. Risque : une instance exposée sans administrateur affiche la création du premier administrateur au premier visiteur.
- **D2. Basic (`AUTH_USER`/`AUTH_PASSWORD`).** **Ancien nom accepté une version comme alias d'`ADMIN_USER`/`ADMIN_PASSWORD`, avec avertissement. Continuité : au démarrage, migration idempotente et journalisée de `.users/local` vers `.users/<ADMIN_USER>` et des jetons `local` vers ce compte**, si la cible n'existe pas. Alternative : `ADMIN_USER=local`, sans migration.
- **D3. OIDC sans e-mail.** **Renommage idempotent `.users/sub-<sub>` vers `.users/oidc.<sub>` et des jetons correspondants au démarrage.** Les jetons OIDC restent refusés tant que leur titulaire ne s'est pas reconnecté une fois (compte créé à la connexion) : écrit dans la PR et le README.
- **D4. Titre et logo.** **Repris une fois de `.settings.json`/`.logo.png` dans les réglages de la lib (`settings.json`, `logo`), puis gérés dans l'onglet Général (administrateurs).**
- **D5. Réglages de l'app** (canal Excalidraw, rétention de la poubelle, tri par défaut, révocation de tous les liens de partage) : aujourd'hui modifiables par tout utilisateur. **Réservés aux administrateurs**, comme l'onglet Général.
- **D6. Noms réservés à la racine.** La lib écrit `settings.json` et `logo` (non cachés) dans `DATA_DIR`, qui est aussi la racine de l'arborescence partagée. **L'app refuse ces deux noms à la racine** (dossier ou schéma) ; un conflit existant est signalé au démarrage.
- **D7. `OIDC_SCOPES`.** **Défaut d'Excalicloud conservé (`openid profile email`)**, la lib ajoute `groups` que certains fournisseurs refusent.
- **D8. CSP.** **`web.DefaultPolicy` + le strict nécessaire à Excalidraw**, déterminé au test (probablement `'wasm-unsafe-eval'` pour l'export avec polices, `https://libraries.excalidraw.com` pour l'import de bibliothèques), justifié en commentaire. CSP du reverse proxy à retirer s'il y en a une.
- **D9. Modale de paramètres.** **Général, Mon compte, Jetons d'API, Utilisateurs, Intégration, puis Excalidraw, Poubelle, Liens de partage, Affichage (tri).** « À propos » reste dans le menu utilisateur.
- **D10.** Sessions perdues une fois (cookie préfixé `excalicloud`) ; `PUBLIC_URL` déduite d'`OIDC_REDIRECT_URL` si vide (comportement actuel conservé dans l'app).
