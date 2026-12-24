// Tampilan pembeli dipilih dari id nota: nota yang sama selalu memakai sosok yang sama.
export type Hair = 'short' | 'bob' | 'curly' | 'hijab';
export type Look = { skin: string; hair: Hair; hairColor: string; shirt: string };

const SKINS = ['#f6c9a0', '#d9986a', '#a96b45', '#8a5236'];
const HAIRS: Hair[] = ['short', 'hijab', 'bob', 'curly'];
const COLORS = ['#7c55e0', '#2fb581', '#f06fa4', '#2f7bea', '#f0a328', '#26a3b5'];

function hash(s: string): number {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  h ^= h >>> 15;
  return h >>> 0;
}

export function lookFor(id: string): Look & { scooter: boolean } {
  const h = hash(id);
  const hair = HAIRS[(h >>> 4) % HAIRS.length];
  const shirt = COLORS[(h >>> 8) % COLORS.length];
  return {
    skin: SKINS[(h >>> 12) % SKINS.length],
    hair,
    hairColor: hair === 'hijab' ? shirt : '#1d1a26',
    shirt,
    scooter: h % 5 === 0 // hiasan saja: tidak menandakan jenis pesanan
  };
}
