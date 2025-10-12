import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import { View } from '../View';
import { SensorData } from '../../types';

/**
 * 3D visualization view showing rover orientation and heading
 */
export class ThreeView implements View {
  private scene: THREE.Scene;
  private camera: THREE.PerspectiveCamera;
  private renderer: THREE.WebGLRenderer;
  private controls: OrbitControls;
  private roverGroup: THREE.Group;
  private headingArrow: THREE.Group;
  private canvas: HTMLCanvasElement;
  private animationId: number | null = null;
  private isActive = false;
  private currentYawOffset = 0;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;

    // Scene setup
    this.scene = new THREE.Scene();
    this.scene.background = new THREE.Color(0x0a0e27);

    // Camera setup
    this.camera = new THREE.PerspectiveCamera(
      75,
      canvas.clientWidth / canvas.clientHeight,
      0.1,
      1000
    );
    this.camera.position.set(3, 2, 3);
    this.camera.lookAt(0, 0, 0);

    // Renderer setup
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: true });
    this.renderer.setSize(canvas.clientWidth, canvas.clientHeight);
    this.renderer.shadowMap.enabled = true;

    // OrbitControls setup
    this.controls = new OrbitControls(this.camera, this.renderer.domElement);
    this.controls.enableDamping = true;
    this.controls.dampingFactor = 0.05;
    this.controls.screenSpacePanning = false;
    this.controls.minDistance = 2;
    this.controls.maxDistance = 10;
    this.controls.maxPolarAngle = Math.PI / 2;

    // Lighting
    const ambientLight = new THREE.AmbientLight(0xffffff, 0.5);
    this.scene.add(ambientLight);

    const directionalLight = new THREE.DirectionalLight(0xffffff, 0.8);
    directionalLight.position.set(5, 10, 5);
    directionalLight.castShadow = true;
    this.scene.add(directionalLight);

    // Grid
    const gridHelper = new THREE.GridHelper(10, 10, 0x444444, 0x222222);
    this.scene.add(gridHelper);

    // Create rover
    this.roverGroup = this.createRover();
    this.scene.add(this.roverGroup);

    // Create heading arrow
    this.headingArrow = this.createHeadingArrow();
    this.scene.add(this.headingArrow);

    // Handle window resize
    window.addEventListener('resize', () => this.onWindowResize());
  }

  private createRover(): THREE.Group {
    const roverGroup = new THREE.Group();

    // Rover body - make it longer (Z) than wide (X)
    const bodyGeometry = new THREE.BoxGeometry(1.0, 0.3, 1.5);
    const bodyMaterial = new THREE.MeshStandardMaterial({ color: 0x667eea });
    const body = new THREE.Mesh(bodyGeometry, bodyMaterial);
    body.rotation.y = Math.PI / 2; // Rotate 90 degrees
    body.castShadow = true;
    roverGroup.add(body);

    // Wheels
    const wheelGeometry = new THREE.CylinderGeometry(0.15, 0.15, 0.1, 16);
    const wheelMaterial = new THREE.MeshStandardMaterial({ color: 0x333333 });

    // Position wheels closer to body (body rotated 90°, effectively 1.5 in X, 1.0 in Z)
    // Body edges after rotation: X = ±0.75, Z = ±0.5
    const wheelPositions: [number, number, number][] = [
      [-0.65, -0.15, -0.7],  // Front left
      [0.65, -0.15, -0.7],   // Front right
      [-0.65, -0.15, 0.7],   // Back left
      [0.65, -0.15, 0.7],    // Back right
    ];

    wheelPositions.forEach((pos) => {
      const wheel = new THREE.Mesh(wheelGeometry, wheelMaterial);
      wheel.rotation.x = Math.PI / 2; // Rotate around X axis to face forward/back
      wheel.position.set(...pos);
      wheel.castShadow = true;
      roverGroup.add(wheel);
    });

    return roverGroup;
  }

  private createHeadingArrow(): THREE.Group {
    const headingArrow = new THREE.Group();
    const arrowGeometry = new THREE.ConeGeometry(0.2, 0.6, 4);
    const arrowMaterial = new THREE.MeshStandardMaterial({
      color: 0x4ade80,
      emissive: 0x2a7a4a,
    });
    const arrow = new THREE.Mesh(arrowGeometry, arrowMaterial);
    arrow.rotation.x = Math.PI / 2; // Point in -Z direction
    arrow.position.set(0, 0, 0);
    headingArrow.add(arrow);
    headingArrow.position.y = 0.8; // Hover above rover
    return headingArrow;
  }

  private onWindowResize(): void {
    this.camera.aspect = this.canvas.clientWidth / this.canvas.clientHeight;
    this.camera.updateProjectionMatrix();
    this.renderer.setSize(this.canvas.clientWidth, this.canvas.clientHeight);
  }

  private animate = (): void => {
    if (!this.isActive) return;
    this.animationId = requestAnimationFrame(this.animate);
    this.controls.update();
    this.renderer.render(this.scene, this.camera);
  };

  private updateOrientation(roll: number, pitch: number, yaw: number): void {
    // Convert degrees to radians
    const rollRad = (roll * Math.PI) / 180;
    const pitchRad = (pitch * Math.PI) / 180;
    const yawRad = (yaw * Math.PI) / 180;

    // Apply full orientation to rover body
    this.roverGroup.rotation.x = pitchRad;
    this.roverGroup.rotation.y = yawRad;
    this.roverGroup.rotation.z = rollRad;

    // Apply corrected heading to compass arrow (yaw + offset, stays level)
    const correctedYaw = yaw + this.currentYawOffset;
    this.headingArrow.rotation.y = (correctedYaw * Math.PI) / 180;
  }

  public setYawOffset(offset: number): void {
    this.currentYawOffset = offset;
  }

  // View interface implementation
  public onActivate(): void {
    this.isActive = true;
    this.canvas.style.display = 'block';
    this.animate();
  }

  public onDeactivate(): void {
    this.isActive = false;
    this.canvas.style.display = 'none';
    if (this.animationId !== null) {
      cancelAnimationFrame(this.animationId);
      this.animationId = null;
    }
  }

  public onDataUpdate(data: SensorData): void {
    this.updateOrientation(data.roll, data.pitch, data.yaw);
  }

  public dispose(): void {
    this.onDeactivate();
    this.renderer.dispose();
    // Clean up geometries and materials
    this.scene.traverse((object) => {
      if (object instanceof THREE.Mesh) {
        object.geometry.dispose();
        if (object.material instanceof THREE.Material) {
          object.material.dispose();
        }
      }
    });
  }
}
