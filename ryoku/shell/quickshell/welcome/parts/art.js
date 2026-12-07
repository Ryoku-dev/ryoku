.pragma library

// the figures the tour stands beside: real photographs of sculpture and masks, cut out and
// graded by ryoku.dev (ryoku-site shared/ryoku-art-classical.ts and ryoku-art-japan.ts),
// each with the credit its licence asks for
var figures = {
    hannya: { file: "hannya.webp",
        credit: "Hannya mask, Hayashi Kihei · Tokyo National Museum · public domain",
        source: "https://commons.wikimedia.org/wiki/File:Noh_Mask,_%22Hannya%22_type,_%E8%83%BD%E9%9D%A2_%E8%88%AC%E8%8B%A5.jpg" },
    zeus: { file: "zeus.webp",
        credit: "Zeus of Otricoli · photo Joseolgon · CC BY 4.0",
        source: "https://commons.wikimedia.org/wiki/File:Bust_of_Otricoli_Zeus.jpg" },
    hercules: { file: "hercules.webp",
        credit: "Farnese Hercules · photo Marie-Lan Nguyen · CC BY 2.5",
        source: "https://commons.wikimedia.org/wiki/File:Herakles_Farnese_MAN_Napoli_Inv6001_n01.jpg" },
    rikishi: { file: "rikishi.webp",
        credit: "Kongō Rikishi, Kōfuku-ji · public domain",
        source: "https://commons.wikimedia.org/wiki/File:Kongorikishi_Kofukuji_1.jpg" },
    general: { file: "general.webp",
        credit: "Heavenly General · The Met · CC0",
        source: "https://commons.wikimedia.org/wiki/File:%E5%8D%81%E4%BA%8C%E7%A5%9E%E5%B0%86%E3%81%AE%E5%86%85-Six_of_the_Twelve_Divine_Generals_(J%C5%ABni_shinsh%C5%8D)_MET_2015_300_254_a_F_Burke.jpg" }
};

function figure(id) {
    return figures[id] || null;
}
