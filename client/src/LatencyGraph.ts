export class LatencyGraph {
  private samples: number[] = [];
  private maxSamples: number;
  private svgElement: SVGSVGElement;
  private pathElement: SVGPathElement;
  private textElement: SVGTextElement;
  private width: number;
  private height: number;

  constructor(svgId: string, maxSamples: number = 100, width: number = 120, height: number = 40) {
    this.maxSamples = maxSamples;
    this.width = width;
    this.height = height;

    const svg = document.getElementById(svgId);
    if (!svg) {
      throw new Error(`SVG element with id '${svgId}' not found`);
    }

    this.svgElement = svg as unknown as SVGSVGElement;
    this.svgElement.setAttribute('viewBox', `0 0 ${width} ${height}`);
    this.svgElement.setAttribute('preserveAspectRatio', 'none');

    // Create path for the line graph
    this.pathElement = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    this.pathElement.setAttribute('fill', 'none');
    this.pathElement.setAttribute('stroke', 'rgba(255, 255, 255, 0.8)');
    this.pathElement.setAttribute('stroke-width', '1.5');
    this.pathElement.setAttribute('vector-effect', 'non-scaling-stroke');
    this.svgElement.appendChild(this.pathElement);

    // Create text element for current latency value
    this.textElement = document.createElementNS('http://www.w3.org/2000/svg', 'text');
    this.textElement.setAttribute('x', '4');
    this.textElement.setAttribute('y', '12');
    this.textElement.setAttribute('font-size', '10');
    this.textElement.setAttribute('font-weight', 'bold');
    this.textElement.setAttribute('fill', 'rgba(255, 255, 255, 0.9)');
    this.textElement.textContent = '-- ms';
    this.svgElement.appendChild(this.textElement);
  }

  public addSample(latencyMs: number): void {
    // Add new sample
    this.samples.push(latencyMs);

    // Keep only the last N samples
    if (this.samples.length > this.maxSamples) {
      this.samples.shift();
    }

    // Update the graph
    this.render();
  }

  private render(): void {
    if (this.samples.length === 0) {
      return;
    }

    // Update text with current latency
    const currentLatency = this.samples[this.samples.length - 1];
    this.textElement.textContent = `${Math.round(currentLatency)} ms`;

    // Calculate min/max for scaling (with some padding)
    const minLatency = Math.max(0, Math.min(...this.samples) - 5);
    const maxLatency = Math.max(...this.samples) + 5;
    const range = maxLatency - minLatency || 1; // Avoid division by zero

    // Generate path data
    const points: string[] = [];
    const stepX = this.width / Math.max(this.maxSamples - 1, 1);

    this.samples.forEach((latency, index) => {
      // X position (spread across width, right-aligned)
      const startIndex = Math.max(0, this.maxSamples - this.samples.length);
      const x = (startIndex + index) * stepX;

      // Y position (inverted because SVG coordinates go top-down)
      const normalizedValue = (latency - minLatency) / range;
      const y = this.height - (normalizedValue * this.height);

      points.push(`${x.toFixed(2)},${y.toFixed(2)}`);
    });

    // Create path
    if (points.length > 0) {
      const pathData = `M ${points.join(' L ')}`;
      this.pathElement.setAttribute('d', pathData);
    }

    // Update stroke color based on latency
    const avgLatency = this.samples.reduce((a, b) => a + b, 0) / this.samples.length;
    let strokeColor: string;
    if (avgLatency < 20) {
      strokeColor = 'rgba(74, 222, 128, 0.9)'; // Green - excellent
    } else if (avgLatency < 50) {
      strokeColor = 'rgba(251, 191, 36, 0.9)'; // Yellow - good
    } else if (avgLatency < 100) {
      strokeColor = 'rgba(251, 146, 60, 0.9)'; // Orange - fair
    } else {
      strokeColor = 'rgba(239, 68, 68, 0.9)'; // Red - poor
    }
    this.pathElement.setAttribute('stroke', strokeColor);
  }

  public clear(): void {
    this.samples = [];
    this.pathElement.setAttribute('d', '');
    this.textElement.textContent = '-- ms';
  }

  public setMaxSamples(maxSamples: number): void {
    this.maxSamples = maxSamples;
    if (this.samples.length > maxSamples) {
      this.samples = this.samples.slice(-maxSamples);
      this.render();
    }
  }
}
