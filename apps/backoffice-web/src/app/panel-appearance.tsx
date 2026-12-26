import { createContext, useContext, useId, useState, type ReactNode } from "react";
import { IconButton, ListItemIcon, ListItemText, Menu, MenuItem, ThemeProvider, Tooltip, createTheme } from "@mui/material";
import LightModeOutlined from "@mui/icons-material/LightModeOutlined";
import DarkModeOutlined from "@mui/icons-material/DarkModeOutlined";
import SettingsBrightnessOutlined from "@mui/icons-material/SettingsBrightnessOutlined";
import CheckOutlined from "@mui/icons-material/CheckOutlined";
import { panelAppearanceOptions, usePanelAppearance } from "../../../../packages/identity-client/panel-appearance";

const appearanceIcons = {
  light: LightModeOutlined,
  dark: DarkModeOutlined,
  system: SettingsBrightnessOutlined,
};

const sharedTheme = {
  direction: "rtl",
  typography: {
    fontFamily: "Vazirmatn, Tahoma, sans-serif",
    button: { textTransform: "none", fontWeight: 600 },
  },
  shape: { borderRadius: 10 },
  components: {
    MuiTextField: { defaultProps: { size: "small", fullWidth: true, InputLabelProps: { shrink: true } } },
    MuiButton: { defaultProps: { disableElevation: true } },
    MuiDialog: { defaultProps: { dir: "rtl" } },
  },
} as const;

const themes = {
  light: createTheme({
    ...sharedTheme,
    palette: { mode: "light", primary: { main: "#8d2457" }, background: { default: "#f6f5f8" }, text: { primary: "#221c2a", secondary: "#665d71" } },
  }),
  dark: createTheme({
    ...sharedTheme,
    palette: {
      mode: "dark",
      primary: { main: "#f2a9c8", contrastText: "#261321" },
      background: { default: "#17131d", paper: "#211b28" },
      text: { primary: "#f4eaf3", secondary: "#c5b7cd" },
      divider: "#4b3b50",
    },
  }),
};

const AppearanceContext = createContext<ReturnType<typeof usePanelAppearance> | null>(null);

export function PanelAppearanceProvider({ children }: { children: ReactNode }) {
  const appearance = usePanelAppearance();
  return <AppearanceContext.Provider value={appearance}>
    <ThemeProvider theme={themes[appearance.mode]}>{children}</ThemeProvider>
  </AppearanceContext.Provider>;
}

export function PanelAppearanceMenu() {
  const appearance = useContext(AppearanceContext);
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const id = useId();
  if (!appearance) return null;
  const { preference, selectAppearance } = appearance;
  const CurrentIcon = appearanceIcons[preference];
  const currentLabel = panelAppearanceOptions.find(option => option.value === preference)?.label;
  const label = `ظاهر پنل: ${currentLabel}`;

  return <>
    <Tooltip title={label}>
      <IconButton
        id={id + "-button"}
        className="panel-appearance-button"
        aria-label={label}
        aria-haspopup="menu"
        aria-controls={anchor ? id + "-menu" : undefined}
        aria-expanded={Boolean(anchor)}
        size="small"
        onClick={event => setAnchor(event.currentTarget)}
      >
        <CurrentIcon fontSize="small" />
      </IconButton>
    </Tooltip>
    <Menu
      id={id + "-menu"}
      anchorEl={anchor}
      open={Boolean(anchor)}
      onClose={() => setAnchor(null)}
      MenuListProps={{ "aria-labelledby": id + "-button" }}
    >
      {panelAppearanceOptions.map(({ value, label }) => {
        const Icon = appearanceIcons[value];
        return <MenuItem
          key={value}
          role="menuitemradio"
          aria-checked={value === preference}
          selected={value === preference}
          onClick={() => { selectAppearance(value); setAnchor(null); }}
        >
          <ListItemIcon><Icon fontSize="small" /></ListItemIcon>
          <ListItemText>{label}</ListItemText>
          {value === preference && <CheckOutlined fontSize="small" sx={{ marginInlineStart: 2 }} />}
        </MenuItem>;
      })}
    </Menu>
  </>;
}
