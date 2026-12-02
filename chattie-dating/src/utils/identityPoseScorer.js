const visionWasmURL = 'https://cdn.jsdelivr.net/npm/@mediapipe/tasks-vision@1.1.1/wasm';
const gestureModelURL = 'https://storage.googleapis.com/mediapipe-models/gesture_recognizer/gesture_recognizer/float16/1/gesture_recognizer.task';

const expectedGestures = {
  two_fingers: 'Victory',
  thumbs_up: 'Thumb_Up',
  left_hand_up: 'Open_Palm',
  right_hand_up: 'Open_Palm',
};

let visionFilesetPromise;

async function getVisionFileset() {
  if (!visionFilesetPromise) {
    visionFilesetPromise = import('@mediapipe/tasks-vision')
      .then(({ FilesetResolver }) => FilesetResolver.forVisionTasks(visionWasmURL))
      .catch((error) => {
        visionFilesetPromise = undefined;
        throw error;
      });
  }
  return visionFilesetPromise;
}

export async function scoreIdentityPose(imageBlob, poseCode) {
  const expectedGesture = expectedGestures[poseCode];
  if (!expectedGesture) throw new Error('No gesture mapping exists for this verification pose.');
  if (typeof createImageBitmap !== 'function') throw new Error('This browser cannot process local images.');

  const imageBitmap = await createImageBitmap(imageBlob);
  let recognizer;
  try {
    const [vision, { GestureRecognizer }] = await Promise.all([
      getVisionFileset(),
      import('@mediapipe/tasks-vision'),
    ]);
    recognizer = await GestureRecognizer.createFromOptions(vision, {
      baseOptions: { modelAssetPath: gestureModelURL },
      runningMode: 'IMAGE',
      numHands: 2,
      minHandDetectionConfidence: 0.35,
      minHandPresenceConfidence: 0.35,
      minTrackingConfidence: 0.35,
    });

    const result = recognizer.recognize(imageBitmap);
    const predictions = (result.gestures || [])
      .map((categories) => categories[0])
      .filter(Boolean)
      .sort((left, right) => right.score - left.score);
    const bestPrediction = predictions[0];
    if (!bestPrediction) {
      return {
        available: true,
        matched: false,
        score: 0,
        prediction: 'No hand detected',
        confidence: 0,
      };
    }

    const matchingPrediction = predictions.find((prediction) => prediction.categoryName === expectedGesture);
    return {
      available: true,
      matched: Boolean(matchingPrediction),
      score: matchingPrediction ? Math.round(matchingPrediction.score * 100) : 0,
      prediction: bestPrediction.categoryName,
      confidence: Math.round(bestPrediction.score * 100),
    };
  } finally {
    imageBitmap.close();
    recognizer?.close();
  }
}
