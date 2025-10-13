declare module 'simplify-js' {
  export interface Point {
    x: number;
    y: number;
  }

  /**
   * Simplify a polyline using the Ramer-Douglas-Peucker algorithm
   * @param points Array of points with x and y coordinates
   * @param tolerance Tolerance for simplification (higher = more simplification)
   * @param highestQuality If true, uses slower but more accurate algorithm
   * @returns Simplified array of points
   */
  function simplify<T extends Point>(
    points: T[],
    tolerance?: number,
    highestQuality?: boolean
  ): T[];

  export default simplify;
}
