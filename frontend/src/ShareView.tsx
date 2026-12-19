import { useCallback, useEffect, useRef, useState } from "react";
import { Excalidraw } from "@excalidraw/excalidraw";
import type { AppState, ExcalidrawImperativeAPI, ExcalidrawInitialDataState } from "@excalidraw/excalidraw/types";
import { api, type PublicScene } from "./api";
import { DEFAULT_TITLE, THEME_KEY } from "./brand";
import { fitScene } from "./fit";
import { Logo } from "./Logo";
import { DownloadIcon, EyeIcon, TopBar, useTheme } from "@vbloglib/ui";

/** Vue publique d'un schéma partagé (/s/<jeton>) : lecture seule, sans explorateur. */
export function ShareView({ token }: { token: string }) {
  const [data, setData] = useState<PublicScene | null>(null);
  const [error, setError] = useState<string | null>(null);
  const themeApi = useTheme(THEME_KEY);
  const theme = themeApi.theme;
  const excalidraw = useRef<ExcalidrawImperativeAPI | null>(null);
  const fitted = useRef(false);

  const onApi = useCallback((ex: ExcalidrawImperativeAPI | null) => {
    excalidraw.current = ex;
  }, []);
  // excalidrawAPI jusqu'à la 0.18, onExcalidrawAPI sur le canal next.
  const apiProps = { excalidrawAPI: onApi, onExcalidrawAPI: onApi } as object;

  // Premier rendu : cadrage sur l'ensemble du schéma.
  const onChange = useCallback((_elements: unknown, appState: AppState) => {
    if (appState.isLoading || fitted.current || !excalidraw.current) return;
    fitted.current = true;
    fitScene(excalidraw.current);
  }, []);

  useEffect(() => {
    api
      .publicScene(token)
      .then(setData)
      .catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [token]);

  const title = data?.title || DEFAULT_TITLE;
  useEffect(() => {
    document.title = data ? `${data.name} – ${title}` : title;
  }, [data, title]);

  const download = () => {
    if (!data) return;
    const url = URL.createObjectURL(new Blob([JSON.stringify(data.scene)], { type: "application/json" }));
    const a = Object.assign(document.createElement("a"), { href: url, download: `${data.name}.excalidraw` });
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  };

  const initialData: ExcalidrawInitialDataState | null = data && {
    elements: (data.scene.elements ?? []) as ExcalidrawInitialDataState["elements"],
    appState: { ...(data.scene.appState ?? {}), theme } as ExcalidrawInitialDataState["appState"],
    files: (data.scene.files ?? {}) as ExcalidrawInitialDataState["files"],
  };

  return (
    <div className="share-view">
      <TopBar
        title={title}
        logo={data?.logo || <Logo dark={theme === "dark"} />}
        center={
          data && (
            <span className="share-name" title={data.name}>
              {data.name}
            </span>
          )
        }
        status={[{ id: "readonly", icon: <EyeIcon />, label: "Lecture seule : ce schéma est partagé sans modification possible", tone: "info" }]}
        actions={
          data && (
            <button className="vbl-icon-btn" onClick={download} title="Télécharger le fichier .excalidraw" aria-label="Télécharger">
              <DownloadIcon />
            </button>
          )
        }
        theme={themeApi}
      />
      <main className="canvas">
        {initialData ? (
          <Excalidraw
            initialData={initialData}
            viewModeEnabled
            {...apiProps}
            onChange={onChange}
            theme={theme}
            langCode="fr-FR"
            name={data!.name}
            UIOptions={{
              canvasActions: {
                loadScene: false,
                saveToActiveFile: false,
                clearCanvas: false,
                changeViewBackgroundColor: false,
                toggleTheme: false,
                export: false,
                saveAsImage: true,
              },
            }}
          />
        ) : (
          <div className="placeholder muted">
            <p>{error ?? "Chargement…"}</p>
          </div>
        )}
      </main>
    </div>
  );
}
