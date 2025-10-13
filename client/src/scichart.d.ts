declare module 'scichart/index.dev.mjs' {
  export class SciChartSurface {
    static configure(config: any): void;
    static create(element: HTMLElement): Promise<any>;
    static setRuntimeLicenseKey(key: string): Promise<void>;
    xAxes: any;
    yAxes: any;
    renderableSeries: any;
    chartModifiers: any;
    delete(): void;
  }

  export class NumericAxis {
    constructor(context: any, options?: any);
    visibleRange: any;
  }

  export class FastLineRenderableSeries {
    constructor(context: any, options?: any);
  }

  export class XyDataSeries {
    constructor(context: any, options?: any);
    append(x: number, y: number): void;
    count(): number;
    removeRange(startIndex: number, count: number): void;
    clear(): void;
  }

  export class NumberRange {
    constructor(min: number, max: number);
  }

  export class ZoomPanModifier {
    constructor(options?: any);
  }

  export class MouseWheelZoomModifier {
    constructor(options?: any);
  }

  export class ZoomExtentsModifier {
    constructor(options?: any);
  }

  export class CursorModifier {
    constructor(options?: any);
  }

  export class LegendModifier {
    constructor(options?: any);
  }

  export enum EAxisAlignment {
    Left = 0,
    Right = 1,
    Top = 2,
    Bottom = 3,
  }

  export enum EAutoRange {
    Never = 0,
    Always = 1,
    Once = 2,
  }

  export enum ELegendOrientation {
    Horizontal = 0,
    Vertical = 1,
  }

  export enum ELegendPlacement {
    TopLeft = 0,
    TopRight = 1,
    BottomLeft = 2,
    BottomRight = 3,
  }
}
