/** Where a character's face is in their render: its middle, from 0 at the left and top to 1, and its height as a share of the render's. */
export interface Face {
  x: number;
  y: number;
  size: number;
  /** For two faces side by side: how much of the render's width they take together. */
  span?: number;
}

const face = (x: number, y: number, size: number, span?: number): Face => ({ x, y, size, span });

/**
 * Every character's face in its first costume's render, read off by eye, by character id. Two characters in
 * one render have one face around both (Ice Climbers, Duck Hunt), or, where each face
 * is small, one face's size and the span of both (Pyra and Mythra).
 */
export const FACES: Record<number, Face> = {
  1271: face(0.5, 0.17, 0.09),
  1272: face(0.42, 0.32, 0.32),
  1273: face(0.63, 0.45, 0.3),
  1274: face(0.56, 0.12, 0.14),
  1275: face(0.3, 0.14, 0.14),
  1276: face(0.57, 0.12, 0.11),
  1277: face(0.43, 0.17, 0.15),
  1278: face(0.5, 0.22, 0.13),
  1279: face(0.58, 0.3, 0.32),
  1280: face(0.52, 0.3, 0.3),
  1282: face(0.42, 0.22, 0.3),
  1283: face(0.42, 0.45, 0.75),
  1285: face(0.47, 0.2, 0.2),
  1286: face(0.47, 0.18, 0.2),
  1287: face(0.47, 0.08, 0.11),
  1289: face(0.42, 0.27, 0.2),
  1290: face(0.42, 0.4, 0.5),
  1291: face(0.36, 0.1, 0.11),
  1292: face(0.47, 0.22, 0.24),
  1293: face(0.5, 0.5, 0.9),
  1294: face(0.52, 0.38, 0.3),
  1295: face(0.5, 0.45, 0.8),
  1296: face(0.56, 0.26, 0.12),
  1297: face(0.27, 0.14, 0.11),
  1298: face(0.47, 0.2, 0.17),
  1299: face(0.68, 0.28, 0.38),
  1300: face(0.5, 0.13, 0.11),
  1301: face(0.6, 0.22, 0.3),
  1302: face(0.2, 0.27, 0.35),
  1304: face(0.5, 0.13, 0.11),
  1305: face(0.35, 0.24, 0.32),
  1307: face(0.52, 0.68, 0.35),
  1310: face(0.47, 0.12, 0.16),
  1311: face(0.7, 0.25, 0.38),
  1313: face(0.5, 0.25, 0.38),
  1314: face(0.45, 0.47, 0.32),
  1315: face(0.42, 0.42, 0.6),
  1316: face(0.5, 0.22, 0.09),
  1317: face(0.45, 0.24, 0.14),
  1318: face(0.35, 0.47, 0.4),
  1319: face(0.35, 0.38, 0.4),
  1320: face(0.42, 0.25, 0.14),
  1321: face(0.52, 0.45, 0.14),
  1322: face(0.28, 0.5, 0.15),
  1323: face(0.68, 0.15, 0.22),
  1324: face(0.48, 0.17, 0.13),
  1325: face(0.35, 0.17, 0.15),
  1326: face(0.37, 0.2, 0.14),
  1327: face(0.5, 0.1, 0.12),
  1328: face(0.5, 0.15, 0.13),
  1329: face(0.5, 0.15, 0.12),
  1330: face(0.37, 0.24, 0.12),
  1331: face(0.62, 0.1, 0.13),
  1332: face(0.55, 0.25, 0.3),
  1333: face(0.42, 0.32, 0.38),
  1334: face(0.33, 0.3, 0.38),
  1335: face(0.47, 0.28, 0.38),
  1336: face(0.63, 0.1, 0.11),
  1337: face(0.53, 0.22, 0.2),
  1338: face(0.65, 0.22, 0.3),
  1339: face(0.62, 0.25, 0.25),
  1340: face(0.42, 0.15, 0.16),
  1341: face(0.48, 0.15, 0.13),
  1405: face(0.28, 0.33, 0.38),
  1406: face(0.4, 0.22, 0.22),
  1407: face(0.6, 0.22, 0.16),
  1408: face(0.52, 0.12, 0.13),
  1409: face(0.38, 0.1, 0.11),
  1410: face(0.6, 0.08, 0.12),
  1411: face(0.42, 0.12, 0.11),
  1412: face(0.33, 0.17, 0.1),
  1413: face(0.5, 0.33, 0.38),
  1414: face(0.37, 0.25, 0.35),
  1415: face(0.62, 0.2, 0.32),
  1441: face(0.68, 0.25, 0.42),
  1453: face(0.5, 0.15, 0.11),
  1526: face(0.6, 0.14, 0.14),
  1530: face(0.25, 0.5, 0.25),
  1532: face(0.42, 0.13, 0.11),
  1539: face(0.5, 0.12, 0.12),
  1747: face(0.42, 0.23, 0.18),
  1766: face(0.62, 0.14, 0.22),
  1777: face(0.47, 0.17, 0.1),
  1795: face(0.46, 0.14, 0.13, 0.32),
  1846: face(0.62, 0.1, 0.11),
  1897: face(0.45, 0.12, 0.14),
};

/**
 * The faces of the costumes framed apart from their character's first, by character id and
 * costume: another character (Alex, the Koopalings, Alph), or the same one in another pose.
 */
export const COSTUME_FACES: Record<number, Record<number, Face>> = {
  1275: { 2: face(0.51, 0.15, 0.13), 4: face(0.51, 0.15, 0.13), 6: face(0.51, 0.15, 0.13), 8: face(0.51, 0.15, 0.13) },
  1453: { 7: face(0.48, 0.1, 0.1), 8: face(0.48, 0.1, 0.1) },
  1526: {
    2: face(0.56, 0.25, 0.12), 3: face(0.45, 0.24, 0.12), 4: face(0.48, 0.14, 0.12),
    6: face(0.56, 0.25, 0.12), 7: face(0.45, 0.24, 0.12), 8: face(0.48, 0.14, 0.12),
  },
  1777: { 7: face(0.69, 0.1, 0.1), 8: face(0.69, 0.1, 0.1) },
  1897: {
    2: face(0.49, 0.23, 0.12), 3: face(0.47, 0.3, 0.12), 4: face(0.45, 0.13, 0.12),
    6: face(0.49, 0.23, 0.12), 7: face(0.47, 0.3, 0.12), 8: face(0.45, 0.13, 0.12),
  },
};

/** Where a costume's face is in its render. */
export const faceOf = (id: number, costume: number): Face | undefined => COSTUME_FACES[id]?.[costume] ?? FACES[id];
