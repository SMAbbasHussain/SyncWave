import React, { useEffect, useRef, useState } from 'react';
import * as THREE from 'three';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';
import { RoomEnvironment } from 'three/addons/environments/RoomEnvironment.js';

const MODE_CAPTIONS = {
  idle: {
    login: 'Crew is watching the door',
    signup: 'New wave incoming — say hi',
  },
  typing: {
    login: 'Following along...',
    signup: 'Getting your badge ready...',
  },
  password: {
    login: 'Not looking, promise.',
    signup: 'Eyes shut tight. Secret safe.',
  },
  peek: {
    login: 'Just a tiny peek...',
    signup: 'Okay, only one eye open...',
  },
  error: {
    login: "Hmm, something didn't match.",
    signup: 'Hold on — check those fields.',
  },
};

const UP_AXIS = new THREE.Vector3(0, 1, 0);
const DOWN_AXIS = new THREE.Vector3(0, -1, 0);
const TEMP_DIR = new THREE.Vector3();
const TEMP_TWIST = new THREE.Quaternion();
const TEMP_AIM = new THREE.Quaternion();

function damp(current, target, lambda, dt) {
  return THREE.MathUtils.lerp(current, target, 1 - Math.exp(-lambda * dt));
}

function dampVec3(vec, tx, ty, tz, lambda, dt) {
  const alpha = 1 - Math.exp(-lambda * dt);
  vec.x = THREE.MathUtils.lerp(vec.x, tx, alpha);
  vec.y = THREE.MathUtils.lerp(vec.y, ty, alpha);
  vec.z = THREE.MathUtils.lerp(vec.z, tz, alpha);
}

function computeLimbQuaternion(shoulderPos, targetPos, twistY, outQuat) {
  TEMP_DIR.subVectors(targetPos, shoulderPos);
  if (TEMP_DIR.lengthSq() < 1e-6) {
    TEMP_DIR.set(0, -1, 0);
  } else {
    TEMP_DIR.normalize();
  }
  TEMP_AIM.setFromUnitVectors(DOWN_AXIS, TEMP_DIR);
  if (twistY !== 0) {
    TEMP_TWIST.setFromAxisAngle(UP_AXIS, twistY);
    outQuat.copy(TEMP_AIM).multiply(TEMP_TWIST);
  } else {
    outQuat.copy(TEMP_AIM);
  }
  return outQuat;
}

function createOwlEyeRig({ scleraRadius, irisColor, lidColor, register }) {
  const eyeRoot = new THREE.Group();

  const rimGeo = new THREE.TorusGeometry(scleraRadius * 1.04, scleraRadius * 0.1, 12, 28);
  const rimMat = new THREE.MeshStandardMaterial({
    color: 0x0b152a,
    roughness: 0.6,
    metalness: 0.1,
  });
  register(rimGeo, rimMat);
  const rim = new THREE.Mesh(rimGeo, rimMat);
  rim.position.z = scleraRadius * 0.25;
  eyeRoot.add(rim);

  const scleraGeo = new THREE.SphereGeometry(scleraRadius, 28, 20);
  const scleraMat = new THREE.MeshStandardMaterial({
    color: 0xf8fbff,
    roughness: 0.16,
    metalness: 0.04,
  });
  register(scleraGeo, scleraMat);
  const sclera = new THREE.Mesh(scleraGeo, scleraMat);
  eyeRoot.add(sclera);

  const gazeGroup = new THREE.Group();

  const irisGeo = new THREE.CylinderGeometry(
    scleraRadius * 0.48,
    scleraRadius * 0.48,
    scleraRadius * 0.12,
    24
  );
  irisGeo.rotateX(Math.PI / 2);
  const irisMat = new THREE.MeshStandardMaterial({
    color: irisColor,
    emissive: irisColor,
    emissiveIntensity: 0.45,
    roughness: 0.2,
    metalness: 0.1,
  });
  register(irisGeo, irisMat);
  const iris = new THREE.Mesh(irisGeo, irisMat);
  iris.position.z = scleraRadius * 0.9;
  gazeGroup.add(iris);

  const pupilGeo = new THREE.CylinderGeometry(
    scleraRadius * 0.27,
    scleraRadius * 0.27,
    scleraRadius * 0.14,
    20
  );
  pupilGeo.rotateX(Math.PI / 2);
  const pupilMat = new THREE.MeshStandardMaterial({
    color: 0x050814,
    roughness: 0.12,
    metalness: 0.2,
  });
  register(pupilGeo, pupilMat);
  const pupil = new THREE.Mesh(pupilGeo, pupilMat);
  pupil.position.z = scleraRadius * 0.93;
  gazeGroup.add(pupil);

  const catchGeo = new THREE.SphereGeometry(scleraRadius * 0.11, 12, 10);
  const catchMat = new THREE.MeshBasicMaterial({ color: 0xffffff });
  register(catchGeo, catchMat);
  const catchlight = new THREE.Mesh(catchGeo, catchMat);
  catchlight.position.set(scleraRadius * 0.19, scleraRadius * 0.2, scleraRadius * 0.97);
  gazeGroup.add(catchlight);

  eyeRoot.add(gazeGroup);

  const lidMat = new THREE.MeshStandardMaterial({
    color: lidColor,
    roughness: 0.45,
    metalness: 0.08,
    side: THREE.DoubleSide,
  });
  const upperGeo = new THREE.SphereGeometry(
    scleraRadius * 1.07,
    24,
    14,
    0,
    Math.PI * 2,
    0,
    Math.PI * 0.54
  );
  const lowerGeo = new THREE.SphereGeometry(
    scleraRadius * 1.06,
    24,
    14,
    0,
    Math.PI * 2,
    Math.PI * 0.46,
    Math.PI * 0.54
  );
  register(upperGeo, lidMat);
  register(lowerGeo);

  const upperLid = new THREE.Mesh(upperGeo, lidMat);
  upperLid.rotation.x = -0.55;
  eyeRoot.add(upperLid);

  const lowerLid = new THREE.Mesh(lowerGeo, lidMat);
  lowerLid.rotation.x = 0.55;
  eyeRoot.add(lowerLid);

  return { eyeRoot, gazeGroup, upperLid, lowerLid };
}

function buildOwlCharacter({
  bodyColor,
  bellyColor,
  tuftColor,
  accentColor,
  irisColor,
  cheekColor,
  scale = 1,
  register,
}) {
  const root = new THREE.Group();
  root.scale.setScalar(scale);

  const bodyMat = new THREE.MeshStandardMaterial({
    color: bodyColor,
    roughness: 0.42,
    metalness: 0.08,
  });
  const bellyMat = new THREE.MeshStandardMaterial({
    color: bellyColor,
    roughness: 0.58,
    metalness: 0.03,
  });
  const beakMat = new THREE.MeshStandardMaterial({
    color: 0xf59e0b,
    roughness: 0.28,
    metalness: 0.14,
  });
  const tuftMat = new THREE.MeshStandardMaterial({
    color: tuftColor,
    roughness: 0.45,
    metalness: 0.08,
  });
  const accentMat = new THREE.MeshStandardMaterial({
    color: accentColor,
    emissive: accentColor,
    emissiveIntensity: 0.35,
    roughness: 0.25,
  });

  // Plump sculpted body
  const lathePoints = [
    new THREE.Vector2(0.0, 0.04),
    new THREE.Vector2(0.24, 0.06),
    new THREE.Vector2(0.42, 0.16),
    new THREE.Vector2(0.53, 0.34),
    new THREE.Vector2(0.57, 0.56),
    new THREE.Vector2(0.54, 0.78),
    new THREE.Vector2(0.46, 0.98),
    new THREE.Vector2(0.36, 1.12),
    new THREE.Vector2(0.0, 1.18),
  ];
  const bodyGeo = new THREE.LatheGeometry(lathePoints, 48);
  register(bodyGeo, bodyMat);
  const body = new THREE.Mesh(bodyGeo, bodyMat);
  body.castShadow = true;
  body.receiveShadow = true;
  root.add(body);

  // Smooth rounded belly patch
  const bellyGeo = new THREE.SphereGeometry(0.39, 32, 24);
  register(bellyGeo, bellyMat);
  const belly = new THREE.Mesh(bellyGeo, bellyMat);
  belly.scale.set(0.88, 1.05, 0.42);
  belly.position.set(0, 0.56, 0.42);
  belly.castShadow = true;
  root.add(belly);

  // Feet
  const toeGeo = new THREE.CapsuleGeometry(0.045, 0.09, 6, 12);
  toeGeo.rotateX(Math.PI / 2);
  register(toeGeo, beakMat);
  [-0.22, 0.22].forEach((fx) => {
    [-0.05, 0, 0.05].forEach((tx, idx) => {
      const toe = new THREE.Mesh(toeGeo, beakMat);
      toe.position.set(fx + tx, 0.05, 0.28 + (idx === 1 ? 0.03 : 0));
      toe.rotation.y = (idx - 1) * 0.25;
      toe.castShadow = true;
      root.add(toe);
    });
  });

  // Head pivot
  const headPivot = new THREE.Group();
  headPivot.position.set(0, 1.32, 0.02);
  root.add(headPivot);

  const headGeo = new THREE.SphereGeometry(0.53, 36, 26);
  register(headGeo);
  const head = new THREE.Mesh(headGeo, bodyMat);
  head.scale.set(1.08, 0.92, 0.96);
  head.castShadow = true;
  headPivot.add(head);

  // Smooth contoured facial mask discs behind eyes
  const discGeo = new THREE.SphereGeometry(0.24, 28, 20);
  const discMat = new THREE.MeshStandardMaterial({
    color: 0xc7dcf7,
    roughness: 0.6,
  });
  register(discGeo, discMat);
  [-0.19, 0.19].forEach((dx) => {
    const disc = new THREE.Mesh(discGeo, discMat);
    disc.scale.set(1.04, 1.02, 0.22);
    disc.position.set(dx, 0.04, 0.44);
    disc.rotation.y = dx * 0.45;
    headPivot.add(disc);
  });

  if (cheekColor) {
    const cheekGeo = new THREE.SphereGeometry(0.075, 16, 12);
    const cheekMat = new THREE.MeshStandardMaterial({
      color: cheekColor,
      roughness: 0.5,
    });
    register(cheekGeo, cheekMat);
    [-0.35, 0.35].forEach((cx) => {
      const cheek = new THREE.Mesh(cheekGeo, cheekMat);
      cheek.scale.set(1.1, 0.65, 0.5);
      cheek.position.set(cx, -0.1, 0.38);
      headPivot.add(cheek);
    });
  }

  // Ear tufts
  const tuftGeo = new THREE.ConeGeometry(0.11, 0.3, 18);
  const tipGeo = new THREE.SphereGeometry(0.038, 12, 10);
  register(tuftGeo, tuftMat);
  register(tipGeo, accentMat);
  [-1, 1].forEach((side) => {
    const tuftGroup = new THREE.Group();
    tuftGroup.position.set(side * 0.38, 0.38, -0.02);
    tuftGroup.rotation.z = -side * 0.42;
    tuftGroup.rotation.x = 0.12;
    const tuft = new THREE.Mesh(tuftGeo, tuftMat);
    tuft.position.y = 0.1;
    tuft.castShadow = true;
    const tip = new THREE.Mesh(tipGeo, accentMat);
    tip.position.y = 0.24;
    tuftGroup.add(tuft, tip);
    headPivot.add(tuftGroup);
  });

  // Beak
  const beakGeo = new THREE.ConeGeometry(0.085, 0.19, 16);
  beakGeo.rotateX(Math.PI * 0.62);
  register(beakGeo);
  const beak = new THREE.Mesh(beakGeo, beakMat);
  beak.position.set(0, -0.06, 0.53);
  beak.castShadow = true;
  headPivot.add(beak);

  // Eyes
  const leftEye = createOwlEyeRig({
    scleraRadius: 0.155,
    irisColor,
    lidColor: bodyColor,
    register,
  });
  leftEye.eyeRoot.position.set(-0.2, 0.05, 0.41);
  leftEye.eyeRoot.rotation.y = -0.14;
  headPivot.add(leftEye.eyeRoot);

  const rightEye = createOwlEyeRig({
    scleraRadius: 0.155,
    irisColor,
    lidColor: bodyColor,
    register,
  });
  rightEye.eyeRoot.position.set(0.2, 0.05, 0.41);
  rightEye.eyeRoot.rotation.y = 0.14;
  headPivot.add(rightEye.eyeRoot);

  // Articulated Wings (oriented down -Y from shoulder pivot)
  const wingGeo = new THREE.SphereGeometry(0.24, 24, 18);
  const wingAccentGeo = new THREE.SphereGeometry(0.14, 18, 14);
  register(wingGeo);
  register(wingAccentGeo);

  const makeWing = (side) => {
    const pivot = new THREE.Group();
    pivot.position.set(side * 0.54, 1.0, 0.08);

    const wing = new THREE.Mesh(wingGeo, tuftMat);
    wing.scale.set(0.45, 1.72, 1.12);
    wing.position.set(0, -0.34, 0);
    wing.castShadow = true;
    pivot.add(wing);

    const badge = new THREE.Mesh(wingAccentGeo, accentMat);
    badge.scale.set(0.35, 0.85, 0.55);
    badge.position.set(side * 0.06, -0.45, 0.09);
    pivot.add(badge);

    root.add(pivot);
    return pivot;
  };

  const leftWing = makeWing(-1);
  const rightWing = makeWing(1);

  register(null, bodyMat);
  register(null, bellyMat);
  register(null, beakMat);
  register(null, tuftMat);
  register(null, accentMat);

  return {
    root,
    headPivot,
    leftEye,
    rightEye,
    leftWing,
    rightWing,
    isRobot: false,
    scale,
  };
}

function buildRobotCharacter({ register }) {
  const root = new THREE.Group();

  const shellMat = new THREE.MeshStandardMaterial({
    color: 0xe6f0fb,
    roughness: 0.25,
    metalness: 0.14,
  });
  const jointMat = new THREE.MeshStandardMaterial({
    color: 0x334155,
    roughness: 0.45,
    metalness: 0.35,
  });
  const visorMat = new THREE.MeshStandardMaterial({
    color: 0x060e20,
    roughness: 0.22,
    metalness: 0.18,
    envMapIntensity: 0.18,
  });
  const cyanMat = new THREE.MeshStandardMaterial({
    color: 0x22d3ee,
    emissive: 0x22d3ee,
    emissiveIntensity: 0.9,
    roughness: 0.18,
  });
  const pupilMat = new THREE.MeshStandardMaterial({
    color: 0x040914,
    roughness: 0.15,
    metalness: 0.2,
  });
  const catchMat = new THREE.MeshBasicMaterial({ color: 0xffffff });

  // Legs / Feet
  const footGeo = new RoundedBoxGeometry(0.22, 0.16, 0.3, 4, 0.06);
  register(footGeo, jointMat);
  [-0.17, 0.17].forEach((fx) => {
    const foot = new THREE.Mesh(footGeo, jointMat);
    foot.position.set(fx, 0.08, 0.04);
    foot.castShadow = true;
    root.add(foot);
  });

  // Torso
  const torsoGeo = new RoundedBoxGeometry(0.68, 0.62, 0.52, 5, 0.16);
  register(torsoGeo, shellMat);
  const torso = new THREE.Mesh(torsoGeo, shellMat);
  torso.position.set(0, 0.48, 0);
  torso.castShadow = true;
  torso.receiveShadow = true;
  root.add(torso);

  // Chest core ring
  const coreRingGeo = new THREE.TorusGeometry(0.11, 0.022, 12, 28);
  register(coreRingGeo, cyanMat);
  const coreRing = new THREE.Mesh(coreRingGeo, cyanMat);
  coreRing.position.set(0, 0.49, 0.265);
  root.add(coreRing);

  // Neck
  const neckGeo = new THREE.CylinderGeometry(0.12, 0.14, 0.14, 18);
  register(neckGeo);
  const neck = new THREE.Mesh(neckGeo, jointMat);
  neck.position.set(0, 0.82, 0);
  root.add(neck);

  // Head pivot
  const headPivot = new THREE.Group();
  headPivot.position.set(0, 1.15, 0);
  root.add(headPivot);

  const headGeo = new RoundedBoxGeometry(0.86, 0.62, 0.62, 6, 0.18);
  register(headGeo);
  const head = new THREE.Mesh(headGeo, shellMat);
  head.castShadow = true;
  headPivot.add(head);

  const visorGeo = new RoundedBoxGeometry(0.7, 0.38, 0.12, 5, 0.08);
  register(visorGeo, visorMat);
  const visor = new THREE.Mesh(visorGeo, visorMat);
  visor.position.set(0, 0.0, 0.27);
  headPivot.add(visor);

  // Side ear pods
  const earGeo = new THREE.CylinderGeometry(0.12, 0.12, 0.09, 20);
  earGeo.rotateZ(Math.PI / 2);
  const earRingGeo = new THREE.TorusGeometry(0.085, 0.018, 10, 24);
  earRingGeo.rotateY(Math.PI / 2);
  register(earGeo);
  register(earRingGeo);
  [-0.44, 0.44].forEach((ex) => {
    const ear = new THREE.Mesh(earGeo, jointMat);
    ear.position.set(ex, 0.0, 0);
    const ring = new THREE.Mesh(earRingGeo, cyanMat);
    ring.position.set(ex + (ex < 0 ? -0.04 : 0.04), 0.0, 0);
    headPivot.add(ear, ring);
  });

  // Antenna
  const antennaGroup = new THREE.Group();
  antennaGroup.position.set(0, 0.31, -0.02);
  const stemGeo = new THREE.CylinderGeometry(0.02, 0.028, 0.22, 12);
  const orbGeo = new THREE.SphereGeometry(0.065, 16, 14);
  register(stemGeo);
  register(orbGeo);
  const stem = new THREE.Mesh(stemGeo, jointMat);
  stem.position.y = 0.1;
  const orb = new THREE.Mesh(orbGeo, cyanMat);
  orb.position.y = 0.22;
  antennaGroup.add(stem, orb);
  headPivot.add(antennaGroup);

  // Visor glowing eyes with readable pupils + top-anchored shutter
  const eyeGeo = new THREE.SphereGeometry(0.095, 22, 16);
  const rPupilGeo = new THREE.SphereGeometry(0.048, 16, 12);
  const rCatchGeo = new THREE.SphereGeometry(0.02, 10, 8);
  const shutterGeo = new RoundedBoxGeometry(0.22, 0.24, 0.04, 3, 0.02);
  register(eyeGeo, pupilMat);
  register(rPupilGeo, catchMat);
  register(rCatchGeo);
  register(shutterGeo);

  const makeVisorEye = (xPos) => {
    const container = new THREE.Group();
    container.position.set(xPos, 0.0, 0.32);

    const eyeCluster = new THREE.Group();
    const glow = new THREE.Mesh(eyeGeo, cyanMat);
    glow.scale.set(1, 1.15, 0.38);
    eyeCluster.add(glow);

    const pupil = new THREE.Mesh(rPupilGeo, pupilMat);
    pupil.scale.set(1, 1.05, 0.4);
    pupil.position.set(0, 0, 0.032);
    eyeCluster.add(pupil);

    const catchlight = new THREE.Mesh(rCatchGeo, catchMat);
    catchlight.position.set(0.025, 0.028, 0.045);
    eyeCluster.add(catchlight);

    container.add(eyeCluster);

    // Pivot anchored at top of eye so eyelid slides cleanly downward
    const shutterPivot = new THREE.Group();
    shutterPivot.position.set(0, 0.115, 0.045);
    const shutter = new THREE.Mesh(shutterGeo, visorMat);
    shutter.position.set(0, -0.115, 0);
    shutterPivot.add(shutter);
    shutterPivot.scale.y = 0.001;
    container.add(shutterPivot);

    headPivot.add(container);
    return { container, eyeCluster, pupil, shutterPivot };
  };

  const leftVisorEye = makeVisorEye(-0.165);
  const rightVisorEye = makeVisorEye(0.165);

  // Articulated Robot Arms + expressive rounded palms
  const armGeo = new THREE.CapsuleGeometry(0.072, 0.25, 8, 14);
  const handGeo = new RoundedBoxGeometry(0.22, 0.2, 0.14, 4, 0.06);
  const cuffGeo = new THREE.TorusGeometry(0.08, 0.016, 10, 20);
  cuffGeo.rotateX(Math.PI / 2);
  register(armGeo);
  register(handGeo);
  register(cuffGeo);

  const makeArm = (side) => {
    const pivot = new THREE.Group();
    pivot.position.set(side * 0.42, 0.68, 0.04);

    const arm = new THREE.Mesh(armGeo, shellMat);
    arm.position.set(0, -0.17, 0);
    arm.castShadow = true;
    pivot.add(arm);

    const cuff = new THREE.Mesh(cuffGeo, cyanMat);
    cuff.position.set(0, -0.31, 0);
    pivot.add(cuff);

    const hand = new THREE.Mesh(handGeo, jointMat);
    hand.position.set(0, -0.4, 0.01);
    hand.castShadow = true;
    pivot.add(hand);

    root.add(pivot);
    return pivot;
  };

  const leftArm = makeArm(-1);
  const rightArm = makeArm(1);

  register(null, shellMat);

  return {
    root,
    headPivot,
    antennaGroup,
    leftVisorEye,
    rightVisorEye,
    leftArm,
    rightArm,
    isRobot: true,
    scale: 1,
  };
}

function FallbackSvgCrew({ mode }) {
  const hiding = mode === 'password';
  const peeking = mode === 'peek';

  return (
    <div className="sw-fallback-crew" aria-hidden="true">
      <svg viewBox="0 0 360 220" className="sw-fallback-svg" fill="none">
        <ellipse cx="180" cy="196" rx="130" ry="12" fill="rgba(34, 211, 238, 0.12)" />
        {/* Center Owl */}
        <g transform="translate(180 120)">
          <ellipse cx="0" cy="18" rx="46" ry="54" fill="#1a3561" stroke="#38bdf8" strokeWidth="1.5" />
          <ellipse cx="0" cy="30" rx="30" ry="34" fill="#dbeafe" opacity="0.9" />
          <circle cx="0" cy="-24" r="38" fill="#1a3561" stroke="#38bdf8" strokeWidth="1.5" />
          <path d="M-28 -52 L-38 -70 L-12 -56 Z" fill="#14294d" />
          <path d="M28 -52 L38 -70 L12 -56 Z" fill="#14294d" />
          <circle cx="-15" cy="-24" r="12" fill="#f8fbff" />
          <circle cx="15" cy="-24" r="12" fill="#f8fbff" />
          {!hiding && (
            <>
              <circle cx="-14" cy="-24" r="6" fill="#0ea5e9" />
              <circle cx="-14" cy="-24" r="3" fill="#050814" />
              {!peeking ? (
                <>
                  <circle cx="16" cy="-24" r="6" fill="#0ea5e9" />
                  <circle cx="16" cy="-24" r="3" fill="#050814" />
                </>
              ) : (
                <path d="M5 -24 Q15 -18 25 -24" stroke="#0f172a" strokeWidth="3" strokeLinecap="round" />
              )}
            </>
          )}
          {hiding && (
            <>
              <path d="M-25 -24 Q-15 -17 -5 -24" stroke="#0f172a" strokeWidth="3" strokeLinecap="round" />
              <path d="M5 -24 Q15 -17 25 -24" stroke="#0f172a" strokeWidth="3" strokeLinecap="round" />
            </>
          )}
          <path d="M-6 -12 L6 -12 L0 -2 Z" fill="#f59e0b" />
        </g>

        {/* Left Robot */}
        <g transform="translate(82 142)">
          <rect x="-26" y="-8" width="52" height="46" rx="14" fill="#e6f0fb" />
          <rect x="-32" y="-52" width="64" height="44" rx="14" fill="#e6f0fb" />
          <rect x="-25" y="-44" width="50" height="28" rx="8" fill="#060e20" />
          <line x1="0" y1="-52" x2="0" y2="-66" stroke="#334155" strokeWidth="3" />
          <circle cx="0" cy="-69" r="5" fill="#22d3ee" />
          {hiding ? (
            <>
              <line x1="-17" y1="-30" x2="-5" y2="-30" stroke="#22d3ee" strokeWidth="2.5" strokeLinecap="round" />
              <line x1="5" y1="-30" x2="17" y2="-30" stroke="#22d3ee" strokeWidth="2.5" strokeLinecap="round" />
            </>
          ) : (
            <>
              <circle cx="-11" cy="-30" r="5" fill="#22d3ee" />
              {peeking ? (
                <line x1="5" y1="-30" x2="17" y2="-30" stroke="#22d3ee" strokeWidth="2.5" strokeLinecap="round" />
              ) : (
                <circle cx="11" cy="-30" r="5" fill="#22d3ee" />
              )}
            </>
          )}
        </g>

        {/* Right Owlet */}
        <g transform="translate(278 148)">
          <ellipse cx="0" cy="8" rx="34" ry="38" fill="#5b5ef0" />
          <circle cx="0" cy="-22" r="28" fill="#5b5ef0" />
          <circle cx="-11" cy="-22" r="9" fill="#f8fbff" />
          <circle cx="11" cy="-22" r="9" fill="#f8fbff" />
          {!hiding && (
            <>
              <circle cx="-10" cy="-22" r="4.5" fill="#38bdf8" />
              {!peeking && <circle cx="12" cy="-22" r="4.5" fill="#38bdf8" />}
            </>
          )}
          <path d="M-4 -13 L4 -13 L0 -6 Z" fill="#fbbf24" />
        </g>
      </svg>
    </div>
  );
}

export default function AuthMascotScene({
  mode = 'idle',
  typingProgress = 0,
  variant = 'login',
}) {
  const mountRef = useRef(null);
  const modeRef = useRef(mode);
  const typingRef = useRef(typingProgress);
  const errorPulseRef = useRef(0);
  const [webglFailed, setWebglFailed] = useState(false);

  useEffect(() => {
    modeRef.current = mode;
    if (mode === 'error') {
      errorPulseRef.current = 1;
    }
  }, [mode]);

  useEffect(() => {
    typingRef.current = typingProgress;
  }, [typingProgress]);

  useEffect(() => {
    const container = mountRef.current;
    if (!container) return;

    const disposables = { geos: [], mats: [] };
    const register = (geo, mat) => {
      if (geo) disposables.geos.push(geo);
      if (mat) disposables.mats.push(mat);
    };

    let renderer;
    let pmremGenerator;
    let envRT;
    let resizeObserver;
    let disposed = false;

    try {
      renderer = new THREE.WebGLRenderer({
        antialias: true,
        alpha: true,
        powerPreference: 'high-performance',
      });
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
      renderer.toneMapping = THREE.ACESFilmicToneMapping;
      renderer.toneMappingExposure = 1.15;
      renderer.outputColorSpace = THREE.SRGBColorSpace;
      renderer.shadowMap.enabled = true;
      renderer.shadowMap.type = THREE.PCFShadowMap;
      renderer.domElement.className = 'sw-mascot-canvas';
      container.appendChild(renderer.domElement);
    } catch {
      setWebglFailed(true);
      return;
    }

    const scene = new THREE.Scene();

    try {
      pmremGenerator = new THREE.PMREMGenerator(renderer);
      const roomEnv = new RoomEnvironment();
      envRT = pmremGenerator.fromScene(roomEnv, 0.04);
      scene.environment = envRT.texture;
      scene.environmentIntensity = 0.6;
      roomEnv.dispose();
    } catch {
      // Non-fatal if PMREM fails on restricted WebGL context
    }

    const camera = new THREE.PerspectiveCamera(35, 1, 0.1, 40);
    camera.position.set(0, 1.38, 6.75);
    camera.lookAt(0, 0.94, 0);

    // Studio Lighting
    const hemi = new THREE.HemisphereLight(0xdbeafe, 0x091124, 0.72);
    scene.add(hemi);

    const keyLight = new THREE.DirectionalLight(0xfff5ea, 2.25);
    keyLight.position.set(3.2, 5.4, 4.6);
    keyLight.castShadow = true;
    keyLight.shadow.mapSize.set(1024, 1024);
    keyLight.shadow.camera.near = 1;
    keyLight.shadow.camera.far = 16;
    keyLight.shadow.camera.left = -3.2;
    keyLight.shadow.camera.right = 3.2;
    keyLight.shadow.camera.top = 3.2;
    keyLight.shadow.camera.bottom = -3.2;
    keyLight.shadow.bias = -0.0005;
    keyLight.shadow.radius = 4;
    scene.add(keyLight);

    const cyanRim = new THREE.DirectionalLight(0x38bdf8, 1.9);
    cyanRim.position.set(-4.0, 2.8, -3.2);
    scene.add(cyanRim);

    const violetFill = new THREE.PointLight(0x818cf8, 2.8, 12);
    violetFill.position.set(2.5, 1.4, 2.6);
    scene.add(violetFill);

    // Ground shadow catcher + SyncWave orbital rings
    const groundGeo = new THREE.PlaneGeometry(14, 14);
    groundGeo.rotateX(-Math.PI / 2);
    const groundMat = new THREE.ShadowMaterial({ opacity: 0.36 });
    register(groundGeo, groundMat);
    const ground = new THREE.Mesh(groundGeo, groundMat);
    ground.receiveShadow = true;
    scene.add(ground);

    const ringGeo = new THREE.TorusGeometry(2.02, 0.015, 14, 96);
    ringGeo.rotateX(Math.PI / 2);
    const ringMat = new THREE.MeshStandardMaterial({
      color: 0x22d3ee,
      emissive: 0x22d3ee,
      emissiveIntensity: 0.6,
      transparent: true,
      opacity: 0.55,
    });
    register(ringGeo, ringMat);
    const floorRing = new THREE.Mesh(ringGeo, ringMat);
    floorRing.position.y = 0.02;
    scene.add(floorRing);

    const outerRingGeo = new THREE.TorusGeometry(2.38, 0.01, 12, 96);
    outerRingGeo.rotateX(Math.PI / 2);
    const outerRingMat = new THREE.MeshStandardMaterial({
      color: 0x818cf8,
      emissive: 0x6366f1,
      emissiveIntensity: 0.5,
      transparent: true,
      opacity: 0.36,
    });
    register(outerRingGeo, outerRingMat);
    const outerRing = new THREE.Mesh(outerRingGeo, outerRingMat);
    outerRing.position.y = 0.015;
    scene.add(outerRing);

    // Build Trio
    const nova = buildOwlCharacter({
      bodyColor: 0x1a3561,
      bellyColor: 0xdbeafe,
      tuftColor: 0x14294d,
      accentColor: 0x22d3ee,
      irisColor: 0x22d3ee,
      scale: 1.04,
      register,
    });
    nova.root.position.set(0, 0, -0.26);
    scene.add(nova.root);

    const beep = buildRobotCharacter({ register });
    beep.root.position.set(-1.18, 0, 0.34);
    beep.root.rotation.y = 0.2;
    scene.add(beep.root);

    const pip = buildOwlCharacter({
      bodyColor: 0x5b5ef0,
      bellyColor: 0xe0e7ff,
      tuftColor: 0x4338ca,
      accentColor: 0xfbbf24,
      irisColor: 0x38bdf8,
      cheekColor: 0xfb7185,
      scale: 0.76,
      register,
    });
    pip.root.position.set(1.2, 0, 0.38);
    pip.root.rotation.y = -0.22;
    scene.add(pip.root);

    // Precomputed limb targets (local character space)
    const owlRestLeftShoulder = new THREE.Vector3(-0.54, 1.0, 0.08);
    const owlRestRightShoulder = new THREE.Vector3(0.54, 1.0, 0.08);
    const owlRestLeftAim = new THREE.Vector3(-0.62, 0.26, 0.14);
    const owlRestRightAim = new THREE.Vector3(0.62, 0.26, 0.14);

    const owlCoverLeftShoulder = new THREE.Vector3(-0.42, 1.14, 0.3);
    const owlCoverRightShoulder = new THREE.Vector3(0.42, 1.14, 0.3);
    const owlCoverLeftAim = new THREE.Vector3(-0.19, 1.46, 0.68);
    const owlCoverRightAim = new THREE.Vector3(0.19, 1.46, 0.68);
    const owlPeekRightShoulder = new THREE.Vector3(0.48, 1.02, 0.2);
    const owlPeekRightAim = new THREE.Vector3(0.32, 0.92, 0.56);

    const robotRestLeftShoulder = new THREE.Vector3(-0.42, 0.68, 0.04);
    const robotRestRightShoulder = new THREE.Vector3(0.42, 0.68, 0.04);
    const robotRestLeftAim = new THREE.Vector3(-0.48, 0.24, 0.08);
    const robotRestRightAim = new THREE.Vector3(0.48, 0.24, 0.08);

    const robotCoverLeftShoulder = new THREE.Vector3(-0.34, 0.86, 0.22);
    const robotCoverRightShoulder = new THREE.Vector3(0.34, 0.86, 0.22);
    const robotCoverLeftAim = new THREE.Vector3(-0.16, 1.16, 0.44);
    const robotCoverRightAim = new THREE.Vector3(0.16, 1.16, 0.44);
    const robotPeekRightShoulder = new THREE.Vector3(0.4, 0.76, 0.16);
    const robotPeekRightAim = new THREE.Vector3(0.24, 0.72, 0.44);

    const targetQuatLeft = new THREE.Quaternion();
    const targetQuatRight = new THREE.Quaternion();

    const resize = () => {
      if (!container || disposed) return;
      const w = Math.max(container.clientWidth, 1);
      const h = Math.max(container.clientHeight, 1);
      const aspect = w / h;
      camera.aspect = aspect;

      if (h < 340) {
        camera.fov = 34;
        camera.position.set(0, 1.08, 5.55);
        camera.lookAt(0, 0.74, 0);
      } else if (aspect < 1.05) {
        camera.fov = 36;
        camera.position.set(0, 1.42, 7.1 + (1.05 - aspect) * 3.4);
        camera.lookAt(0, 0.94, 0);
      } else {
        camera.fov = 35;
        camera.position.set(0, 1.38, 6.75);
        camera.lookAt(0, 0.94, 0);
      }

      camera.updateProjectionMatrix();
      camera.updateMatrixWorld();
      renderer.setSize(w, h, false);
    };

    resize();
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(resize);
      resizeObserver.observe(container);
    } else {
      window.addEventListener('resize', resize);
    }

    // Canvas-relative pointer tracking -> 3D world target
    const pointerNdc = { x: 0, y: 0.05, active: false };
    const handlePointerMove = (e) => {
      const rect = container.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) return;
      const nx = ((e.clientX - rect.left) / rect.width) * 2 - 1;
      const ny = -(((e.clientY - rect.top) / rect.height) * 2 - 1);
      pointerNdc.x = THREE.MathUtils.clamp(nx, -2.6, 2.6);
      pointerNdc.y = THREE.MathUtils.clamp(ny, -1.8, 1.8);
      pointerNdc.active = true;
    };
    window.addEventListener('pointermove', handlePointerMove, { passive: true });

    const reducedMotionQuery =
      typeof window.matchMedia === 'function'
        ? window.matchMedia('(prefers-reduced-motion: reduce)')
        : null;

    const blinkState = [
      { nextAt: 2.2, closingUntil: 0 },
      { nextAt: 3.4, closingUntil: 0 },
      { nextAt: 4.5, closingUntil: 0 },
    ];

    const worldTarget = new THREE.Vector3(0, 1.15, 2.6);
    const smoothWorldTarget = new THREE.Vector3(0, 1.15, 2.6);
    const unprojVec = new THREE.Vector3();
    const rayDir = new THREE.Vector3();
    const headWorld = new THREE.Vector3();

    const computeCharacterGaze = (char, headLocalY) => {
      headWorld.set(
        char.root.position.x,
        char.root.position.y + headLocalY * char.scale,
        char.root.position.z
      );
      const dx = smoothWorldTarget.x - headWorld.x;
      const dy = smoothWorldTarget.y - headWorld.y;
      const dz = Math.max(1.0, smoothWorldTarget.z - headWorld.z);

      const rawYaw = Math.atan2(dx, dz) - char.root.rotation.y;
      const rawPitch = Math.atan2(dy, Math.hypot(dx, dz));
      return {
        yaw: THREE.MathUtils.clamp(rawYaw, -0.82, 0.82),
        pitch: THREE.MathUtils.clamp(rawPitch, -0.52, 0.52),
      };
    };

    let lastTime = performance.now();
    let elapsed = 0;

    const animateOwl = (owl, idx, dt, currentMode, reduced) => {
      const blink = blinkState[idx];
      if (!reduced && elapsed > blink.nextAt) {
        blink.closingUntil = elapsed + 0.14;
        blink.nextAt = elapsed + 2.8 + Math.random() * 3.4;
      }
      const isNaturalBlink = elapsed < blink.closingUntil;

      if (!reduced) {
        owl.root.position.y = Math.sin(elapsed * 1.9 + idx * 1.3) * 0.025;
      } else {
        owl.root.position.y = 0;
      }

      const shake =
        errorPulseRef.current > 0.01
          ? Math.sin(elapsed * 32 + idx) * 0.18 * errorPulseRef.current
          : 0;

      const gaze = computeCharacterGaze(owl, 1.32);

      let headYaw = gaze.yaw * 0.56 + shake;
      let headPitch = -gaze.pitch * 0.48;
      let headRoll = -gaze.yaw * 0.06;

      let eyeYaw = gaze.yaw * 0.56;
      let eyePitch = -gaze.pitch * 0.5;

      let leftUpperTarget = isNaturalBlink ? 1.15 : -0.55;
      let leftLowerTarget = isNaturalBlink ? -1.15 : 0.55;
      let rightUpperTarget = isNaturalBlink ? 1.15 : -0.55;
      let rightLowerTarget = isNaturalBlink ? -1.15 : 0.55;

      let leftShoulderTarget = owlRestLeftShoulder;
      let rightShoulderTarget = owlRestRightShoulder;
      computeLimbQuaternion(owlRestLeftShoulder, owlRestLeftAim, -0.15, targetQuatLeft);
      computeLimbQuaternion(owlRestRightShoulder, owlRestRightAim, 0.15, targetQuatRight);

      if (currentMode === 'password') {
        headYaw = (idx === 0 ? -0.06 : 0.08) + shake;
        headPitch = 0.06;
        headRoll = idx === 0 ? 0.04 : -0.05;

        eyeYaw = 0;
        eyePitch = 0;
        leftUpperTarget = 1.15;
        leftLowerTarget = -1.15;
        rightUpperTarget = 1.15;
        rightLowerTarget = -1.15;

        leftShoulderTarget = owlCoverLeftShoulder;
        rightShoulderTarget = owlCoverRightShoulder;
        computeLimbQuaternion(owlCoverLeftShoulder, owlCoverLeftAim, -1.15, targetQuatLeft);
        computeLimbQuaternion(owlCoverRightShoulder, owlCoverRightAim, 1.15, targetQuatRight);
      } else if (currentMode === 'peek') {
        headYaw = 0.24;
        headPitch = 0.05;
        headRoll = -0.06;

        eyeYaw = 0.34;
        eyePitch = 0.06;
        leftUpperTarget = 1.15;
        leftLowerTarget = -1.15;
        rightUpperTarget = -0.22;
        rightLowerTarget = 0.45;

        leftShoulderTarget = owlCoverLeftShoulder;
        rightShoulderTarget = owlPeekRightShoulder;
        computeLimbQuaternion(owlCoverLeftShoulder, owlCoverLeftAim, -1.15, targetQuatLeft);
        computeLimbQuaternion(owlPeekRightShoulder, owlPeekRightAim, 0.45, targetQuatRight);
      } else if (currentMode === 'error') {
        leftUpperTarget = -0.75;
        rightUpperTarget = -0.75;
      }

      owl.headPivot.rotation.y = damp(owl.headPivot.rotation.y, headYaw, 11, dt);
      owl.headPivot.rotation.x = damp(owl.headPivot.rotation.x, headPitch, 11, dt);
      owl.headPivot.rotation.z = damp(owl.headPivot.rotation.z, headRoll, 9, dt);

      const clampedEyeYaw = THREE.MathUtils.clamp(eyeYaw, -0.45, 0.45);
      const clampedEyePitch = THREE.MathUtils.clamp(eyePitch, -0.34, 0.34);

      [owl.leftEye, owl.rightEye].forEach((eye) => {
        eye.gazeGroup.rotation.y = damp(eye.gazeGroup.rotation.y, clampedEyeYaw, 15, dt);
        eye.gazeGroup.rotation.x = damp(eye.gazeGroup.rotation.x, clampedEyePitch, 15, dt);
      });

      owl.leftEye.upperLid.rotation.x = damp(owl.leftEye.upperLid.rotation.x, leftUpperTarget, 18, dt);
      owl.leftEye.lowerLid.rotation.x = damp(owl.leftEye.lowerLid.rotation.x, leftLowerTarget, 18, dt);
      owl.rightEye.upperLid.rotation.x = damp(owl.rightEye.upperLid.rotation.x, rightUpperTarget, 18, dt);
      owl.rightEye.lowerLid.rotation.x = damp(owl.rightEye.lowerLid.rotation.x, rightLowerTarget, 18, dt);

      dampVec3(
        owl.leftWing.position,
        leftShoulderTarget.x,
        leftShoulderTarget.y,
        leftShoulderTarget.z,
        12,
        dt
      );
      dampVec3(
        owl.rightWing.position,
        rightShoulderTarget.x,
        rightShoulderTarget.y,
        rightShoulderTarget.z,
        12,
        dt
      );
      const limbAlpha = 1 - Math.exp(-12 * dt);
      owl.leftWing.quaternion.slerp(targetQuatLeft, limbAlpha);
      owl.rightWing.quaternion.slerp(targetQuatRight, limbAlpha);
    };

    const animateRobot = (robot, dt, currentMode, reduced) => {
      const blink = blinkState[1];
      if (!reduced && elapsed > blink.nextAt) {
        blink.closingUntil = elapsed + 0.13;
        blink.nextAt = elapsed + 3.0 + Math.random() * 3.2;
      }
      const isNaturalBlink = elapsed < blink.closingUntil;

      const gaze = computeCharacterGaze(robot, 1.15);

      if (!reduced) {
        robot.root.position.y = Math.sin(elapsed * 2.2 + 0.8) * 0.022;
        robot.antennaGroup.rotation.z = Math.sin(elapsed * 3.4) * 0.07 - gaze.yaw * 0.14;
      } else {
        robot.root.position.y = 0;
        robot.antennaGroup.rotation.z = 0;
      }

      const shake =
        errorPulseRef.current > 0.01
          ? Math.sin(elapsed * 34 + 2) * 0.2 * errorPulseRef.current
          : 0;

      let headYaw = gaze.yaw * 0.58 + shake;
      let headPitch = -gaze.pitch * 0.48;
      let headRoll = -gaze.yaw * 0.06;

      let eyeOffsetX = THREE.MathUtils.clamp(gaze.yaw * 0.11, -0.075, 0.075);
      let eyeOffsetY = THREE.MathUtils.clamp(gaze.pitch * 0.09, -0.055, 0.055);
      let pupilOffsetX = THREE.MathUtils.clamp(gaze.yaw * 0.032, -0.024, 0.024);
      let pupilOffsetY = THREE.MathUtils.clamp(gaze.pitch * 0.026, -0.02, 0.02);

      let leftShutterScale = isNaturalBlink ? 1.0 : 0.001;
      let rightShutterScale = isNaturalBlink ? 1.0 : 0.001;

      let leftShoulderTarget = robotRestLeftShoulder;
      let rightShoulderTarget = robotRestRightShoulder;
      computeLimbQuaternion(robotRestLeftShoulder, robotRestLeftAim, -0.1, targetQuatLeft);
      computeLimbQuaternion(robotRestRightShoulder, robotRestRightAim, 0.1, targetQuatRight);

      if (currentMode === 'password') {
        headYaw = -0.04 + shake;
        headPitch = 0.06;
        headRoll = 0.03;

        eyeOffsetX = 0;
        eyeOffsetY = 0;
        pupilOffsetX = 0;
        pupilOffsetY = 0;
        leftShutterScale = 1.0;
        rightShutterScale = 1.0;

        leftShoulderTarget = robotCoverLeftShoulder;
        rightShoulderTarget = robotCoverRightShoulder;
        computeLimbQuaternion(robotCoverLeftShoulder, robotCoverLeftAim, -0.95, targetQuatLeft);
        computeLimbQuaternion(robotCoverRightShoulder, robotCoverRightAim, 0.95, targetQuatRight);
      } else if (currentMode === 'peek') {
        headYaw = 0.26;
        headPitch = 0.04;
        headRoll = -0.05;

        eyeOffsetX = 0.055;
        eyeOffsetY = -0.008;
        pupilOffsetX = 0.018;
        pupilOffsetY = 0;
        leftShutterScale = 1.0;
        rightShutterScale = 0.3;

        leftShoulderTarget = robotCoverLeftShoulder;
        rightShoulderTarget = robotPeekRightShoulder;
        computeLimbQuaternion(robotCoverLeftShoulder, robotCoverLeftAim, -0.95, targetQuatLeft);
        computeLimbQuaternion(robotPeekRightShoulder, robotPeekRightAim, 0.35, targetQuatRight);
      }

      robot.headPivot.rotation.y = damp(robot.headPivot.rotation.y, headYaw, 11, dt);
      robot.headPivot.rotation.x = damp(robot.headPivot.rotation.x, headPitch, 11, dt);
      robot.headPivot.rotation.z = damp(robot.headPivot.rotation.z, headRoll, 9, dt);

      [robot.leftVisorEye, robot.rightVisorEye].forEach((eye) => {
        eye.eyeCluster.position.x = damp(eye.eyeCluster.position.x, eyeOffsetX, 16, dt);
        eye.eyeCluster.position.y = damp(eye.eyeCluster.position.y, eyeOffsetY, 16, dt);
        eye.pupil.position.x = damp(eye.pupil.position.x, pupilOffsetX, 18, dt);
        eye.pupil.position.y = damp(eye.pupil.position.y, pupilOffsetY, 18, dt);
      });

      robot.leftVisorEye.shutterPivot.scale.y = damp(
        robot.leftVisorEye.shutterPivot.scale.y,
        leftShutterScale,
        20,
        dt
      );
      robot.rightVisorEye.shutterPivot.scale.y = damp(
        robot.rightVisorEye.shutterPivot.scale.y,
        rightShutterScale,
        20,
        dt
      );

      dampVec3(
        robot.leftArm.position,
        leftShoulderTarget.x,
        leftShoulderTarget.y,
        leftShoulderTarget.z,
        12,
        dt
      );
      dampVec3(
        robot.rightArm.position,
        rightShoulderTarget.x,
        rightShoulderTarget.y,
        rightShoulderTarget.z,
        12,
        dt
      );
      const limbAlpha = 1 - Math.exp(-12 * dt);
      robot.leftArm.quaternion.slerp(targetQuatLeft, limbAlpha);
      robot.rightArm.quaternion.slerp(targetQuatRight, limbAlpha);
    };

    const tick = (now) => {
      if (disposed) return;
      const dt = Math.min((now - lastTime) / 1000, 0.05);
      lastTime = now;
      elapsed += dt;

      const reduced = Boolean(reducedMotionQuery && reducedMotionQuery.matches);
      const currentMode = modeRef.current;

      if (errorPulseRef.current > 0) {
        errorPulseRef.current = Math.max(0, errorPulseRef.current - dt * 1.9);
      }

      if (currentMode === 'typing') {
        const aspect = camera.aspect || 1;
        if (aspect >= 1) {
          worldTarget.set(2.4 + (typingRef.current - 0.5) * 0.8, 1.05, 2.6);
        } else {
          worldTarget.set((typingRef.current - 0.5) * 1.8, -0.35, 2.6);
        }
      } else if (pointerNdc.active) {
        unprojVec.set(pointerNdc.x, pointerNdc.y, 0.5).unproject(camera);
        rayDir.copy(unprojVec).sub(camera.position).normalize();
        const t = (2.6 - camera.position.z) / (rayDir.z || -1);
        worldTarget.copy(camera.position).addScaledVector(rayDir, Math.max(1.5, t));
      } else {
        worldTarget.set(0, 1.18, 2.6);
      }

      dampVec3(smoothWorldTarget, worldTarget.x, worldTarget.y, worldTarget.z, 10, dt);

      if (!reduced) {
        floorRing.rotation.y = elapsed * 0.14;
        outerRing.rotation.y = -elapsed * 0.1;
      }

      animateOwl(nova, 0, dt, currentMode, reduced);
      animateRobot(beep, dt, currentMode, reduced);
      animateOwl(pip, 2, dt, currentMode, reduced);

      renderer.render(scene, camera);
    };

    renderer.setAnimationLoop(tick);

    return () => {
      disposed = true;
      renderer.setAnimationLoop(null);
      window.removeEventListener('pointermove', handlePointerMove);
      if (resizeObserver) {
        resizeObserver.disconnect();
      } else {
        window.removeEventListener('resize', resize);
      }
      disposables.geos.forEach((g) => g && g.dispose && g.dispose());
      disposables.mats.forEach((m) => m && m.dispose && m.dispose());
      if (envRT) envRT.dispose();
      if (pmremGenerator) pmremGenerator.dispose();
      renderer.dispose();
      if (renderer.domElement && renderer.domElement.parentNode === container) {
        container.removeChild(renderer.domElement);
      }
    };
  }, []);

  const captionMap = MODE_CAPTIONS[mode] || MODE_CAPTIONS.idle;
  const caption = captionMap[variant] || captionMap.login;

  return (
    <div className="sw-mascot-stage" data-mode={mode}>
      <div className="sw-mascot-canvas-wrap" ref={mountRef}>
        {webglFailed && <FallbackSvgCrew mode={mode} />}
      </div>
      <div className="sw-stage-pill" role="status" aria-live="polite">
        <span
          className={`sw-live-dot ${
            mode === 'password'
              ? 'is-amber'
              : mode === 'error'
                ? 'is-rose'
                : mode === 'peek'
                  ? 'is-cyan'
                  : ''
          }`}
          aria-hidden="true"
        />
        <span>{caption}</span>
      </div>
    </div>
  );
}
