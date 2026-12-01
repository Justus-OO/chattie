const RINGTONE_URL = '/sounds/chattie-ringtone.wav';
const NOTIFICATION_URL = '/sounds/chattie-notification.wav';

let ringtoneAudio;
let notificationAudio;

export function playCallRingtone() {
  if (typeof Audio === 'undefined') return;
  if (!ringtoneAudio) {
    ringtoneAudio = new Audio(RINGTONE_URL);
    ringtoneAudio.loop = true;
    ringtoneAudio.volume = 0.8;
  }
  if (!ringtoneAudio.paused) return;
  ringtoneAudio.currentTime = 0;
  ringtoneAudio.play().catch(error => {
    console.warn('Could not play the incoming call ringtone.', error);
  });
}

export function stopCallRingtone() {
  if (!ringtoneAudio) return;
  ringtoneAudio.pause();
  ringtoneAudio.currentTime = 0;
}

export function playNotificationSound() {
  if (typeof Audio === 'undefined') return;
  if (!notificationAudio) notificationAudio = new Audio(NOTIFICATION_URL);
  const playback = notificationAudio.cloneNode();
  playback.volume = 0.65;
  playback.play().catch(error => {
    console.warn('Could not play the notification sound.', error);
  });
}
