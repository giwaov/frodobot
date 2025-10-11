# Frodobot Client - TypeScript Web Application

Modern TypeScript-based web client for the Frodobot rover, built with Vite.

## Overview

This client application provides three web pages for the Frodobot rover:

**Index Page** - Landing page with system status and navigation

**Dashboard** - Real-time visualization of sensor data:
- 3D rover orientation visualization using Three.js
- RTK GPS status and position accuracy
- IMU data (accelerometer, gyroscope, magnetometer)
- Motor RPMs
- Battery and signal strength

**Calibration Tool** - Sensor calibration utilities:
- Magnetometer calibration with 3D visualization
- IMU calibration workflow

## Project Structure

```
client/
├── src/
│   ├── dashboard.ts      # Main entry point
│   ├── types.ts          # TypeScript interfaces for sensor data
│   ├── scene3d.ts        # Three.js 3D scene management
│   ├── websocket.ts      # WebSocket connection handler
│   ├── ui.ts             # Dashboard UI updates
│   ├── styles.css        # Styles
│   └── vite-env.d.ts     # TypeScript environment declarations
├── index.html            # HTML template
├── package.json          # Dependencies and scripts
├── tsconfig.json         # TypeScript configuration
├── vite.config.ts        # Vite build configuration
└── README.md             # This file
```

## Build System

The dashboard uses **Vite** for fast development and optimized production builds, with **vite-plugin-singlefile** to bundle everything into a single HTML file.

### Development

```bash
# Install dependencies
yarn install

# Start development server with hot reload
yarn dev
```

### Production Build

```bash
# Build for production (outputs to ../dashboard.html)
yarn build

# Or use the Makefile from the parent directory
cd ..
make build-dashboard
```

## Technologies

- **TypeScript** - Type-safe JavaScript
- **Vite** - Fast build tool and dev server
- **Three.js** - 3D graphics for rover visualization
- **WebSocket** - Real-time sensor data streaming

## Output

The build process generates a single `dashboard.html` file (~480KB) that contains:
- All JavaScript code (minified and bundled)
- All CSS styles (inlined)
- Three.js library (bundled)

This single file can be deployed directly to the rover's web server.

## Deployment

The dashboard is automatically deployed when using:

```bash
make deploy      # Deploy both server and dashboard
make update      # Build, deploy, and restart
```

Or deploy just the dashboard:

```bash
cd client
yarn build
cd ..
adb push dashboard.html /data/apps/dashboard.html
```

## Development Tips

1. **Type Safety**: All sensor data types are defined in `types.ts`
2. **Modular Architecture**: Each component (3D scene, WebSocket, UI) is in its own module
3. **Hot Reload**: Use `yarn dev` during development for instant updates
4. **Single File Output**: The production build is a single HTML file for easy deployment

## Features

### RTK GPS Visualization
- Real-time fix type (GPS, DGPS, RTK Float, RTK Fixed)
- Horizontal Position Error (HPE) with smart unit conversion (mm/cm/m)
- Base station distance and location
- Signal strength and satellite count

### 3D Rover Model
- Real-time orientation updates (roll, pitch, yaw)
- Heading arrow with configurable offset
- Smooth animations

### Controls
- Update rate slider (1-50 Hz)
- Yaw offset adjustment for heading correction
- Persistent settings stored on server
