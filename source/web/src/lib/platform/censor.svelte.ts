// Sensor tampilan Platform (mis. saat layar dibagikan): satu pengaturan untuk laporan penjualan dan Live, diingat di
// browser ini. Hanya menutupi tampilan; data dari server tetap lengkap.
export const CENSOR_MODES = ['off', 'name', 'amount', 'both'] as const;
export type CensorMode = (typeof CENSOR_MODES)[number];

const KEY = 'aciraba.platform.censor';
const DOTS = '•••••'; // panjang tetap: tidak membocorkan panjang nama atau besar nominal

function stored(): CensorMode {
  try {
    const v = localStorage.getItem(KEY) as CensorMode;
    if (CENSOR_MODES.includes(v)) return v;
  } catch {
    /* penyimpanan diblokir: abaikan */
  }
  return 'off';
}

let mode = $state<CensorMode>(stored());

export const censor = {
  get mode() {
    return mode;
  },
  set mode(v: CensorMode) {
    mode = v;
    try {
      localStorage.setItem(KEY, v);
    } catch {
      /* penyimpanan diblokir: berlaku sampai halaman dimuat ulang */
    }
  },
  get names() {
    return mode === 'name' || mode === 'both';
  },
  get amounts() {
    return mode === 'amount' || mode === 'both';
  }
};

/** Nama tenant atau outlet: huruf pertama saja saat disensor. */
export const censorName = (s: string) => (censor.names && s ? [...s.trim()][0] + DOTS : s);
/** Nominal yang sudah diformat. */
export const censorAmount = (s: string) => (censor.amounts ? 'Rp ' + DOTS : s);
